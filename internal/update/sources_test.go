package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type stalledBody struct{ ctx context.Context }

func (b stalledBody) Read([]byte) (int, error) { <-b.ctx.Done(); return 0, b.ctx.Err() }

func TestUpdateSources(t *testing.T) {
	name := map[string]string{"darwin-arm64": "FlyQPro-macos-arm64.dmg", "darwin-amd64": "FlyQPro-macos-x86_64.dmg", "windows-amd64": "FlyQPro-amd64-installer.exe"}[platform()]
	if name == "" {
		t.Skip("no installer on this platform")
	}
	data := []byte("signed platform package")
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signed := func(version string) ([]byte, []byte) {
		a := Asset{Name: name, Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
		b, _ := json.Marshal(Manifest{Version: version, Assets: map[string]Asset{platform(): a}})
		return b, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, b)))
	}
	raw, sig := signed("0.1.5")
	meta := fmt.Sprintf(`{"tag_name":"v0.1.5","assets":[{"name":"update.json"},{"name":"update.json.sig"},{"name":%q}]}`, name)
	const primary = giteeFiles + "v0.1.5/"
	const backup = githubFiles + "download/v0.1.5/"
	const latest = githubFiles + "latest/download/"
	for _, scenario := range []string{"primary", "offline", "timeout", "missing", "invalid JSON", "prerelease", "bad tag", "bad signature", "both offline", "stall", "partial", "bad hash", "both corrupt", "unsigned backup", "wrong version", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var requests []string
			s := defaultSources()
			s.key = pub
			s.primaryTimeout = 100 * time.Millisecond
			s.idleTimeout = 60 * time.Millisecond
			s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
				u := r.URL.String()
				requests = append(requests, u)
				reply := func(b []byte) (*http.Response, error) {
					return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
				}
				if scenario == "both offline" {
					return nil, errors.New("offline")
				}
				switch u {
				case giteeLatest:
					switch scenario {
					case "timeout":
						<-r.Context().Done()
						return nil, r.Context().Err()
					case "offline":
						return nil, errors.New("offline")
					case "missing":
						return reply([]byte(strings.Replace(meta, name, "missing", 1)))
					case "prerelease":
						return reply([]byte(strings.Replace(meta, "{", `{"prerelease":true,`, 1)))
					case "bad tag":
						return reply([]byte(strings.Replace(meta, "v0.1.5", "../outside", 1)))
					case "invalid JSON":
						return reply([]byte("<html>login</html>"))
					}
					return reply([]byte(meta))
				case primary + "update.json":
					return reply(raw)
				case primary + "update.json.sig":
					if scenario == "bad signature" {
						return reply([]byte("AAAA"))
					}
					return reply(sig)
				case primary + name:
					switch scenario {
					case "stall":
						resp, _ := reply(nil)
						resp.Body = io.NopCloser(io.MultiReader(bytes.NewReader(data[:2]), stalledBody{r.Context()}))
						return resp, nil
					case "partial":
						return reply(data[:2])
					case "bad hash", "both corrupt", "unsigned backup", "wrong version":
						return reply(bytes.Repeat([]byte("0"), len(data)))
					default:
						return reply(data)
					}
				case latest + "update.json", backup + "update.json":
					if scenario == "wrong version" {
						b, _ := signed("0.1.6")
						return reply(b)
					}
					return reply(raw)
				case latest + "update.json.sig", backup + "update.json.sig":
					if scenario == "wrong version" {
						_, sig := signed("0.1.6")
						return reply(sig)
					}
					if scenario == "unsigned backup" {
						return reply([]byte("AAAA"))
					}
					return reply(sig)
				case backup + name:
					if scenario == "both corrupt" {
						return reply(data[:2])
					}
					return reply(data)
				}
				t.Fatalf("unexpected URL %s", u)
				return nil, nil
			})
			m, err := s.latest(ctx)
			if scenario == "both offline" {
				if err == nil || !strings.Contains(err.Error(), "Gitee") || !strings.Contains(err.Error(), "GitHub") {
					t.Fatal(err)
				}
				return
			}
			if err != nil || !m.Newer("0.1.4") || m.Newer("0.1.5") {
				t.Fatal(m, err)
			}
			var progress []int64
			path, err := s.download(ctx, m, dir, func(n int64) {
				progress = append(progress, n)
				if scenario == "cancel" {
					cancel()
				}
			})
			t.Log(requests, progress)
			if requests[0] != giteeLatest {
				t.Fatal("wrong primary")
			}
			failed := false
			switch scenario {
			case "primary", "cancel":
				if !slices.Equal(requests, []string{giteeLatest, primary + "update.json", primary + "update.json.sig", primary + name}) {
					t.Fatal("unexpected fallback")
				}
				if scenario == "cancel" {
					failed = true
					if !errors.Is(err, context.Canceled) {
						t.Fatal("cancellation ignored", err)
					}
				}
			case "partial", "bad hash", "stall", "both corrupt", "unsigned backup", "wrong version":
				failed = scenario == "both corrupt" || scenario == "unsigned backup" || scenario == "wrong version"
				if !slices.Contains(progress, 0) || !slices.Contains(requests, backup+"update.json.sig") || slices.Contains(requests, latest+"update.json") {
					t.Fatal("missing progress reset or unpinned fallback")
				}
				if (scenario == "unsigned backup" || scenario == "wrong version") && slices.Contains(requests, backup+name) {
					t.Fatal("unverified backup downloaded")
				}
			default:
				if m.gitee || !slices.Contains(requests, latest+"update.json") || !slices.Contains(requests, latest+"update.json.sig") || !slices.Contains(requests, backup+name) {
					t.Fatal("failed to independently check backup")
				}
			}
			files, _ := os.ReadDir(dir)
			if failed {
				if err == nil || path != "" || len(files) > 0 {
					t.Fatal("unsafe download", files, err)
				}
			} else {
				b, readErr := os.ReadFile(path)
				if err != nil || readErr != nil || !bytes.Equal(b, data) || len(files) != 1 || progress[len(progress)-1] != int64(len(data)) {
					t.Fatal("bad result", files, err, readErr)
				}
			}
		})
	}
}

func TestUpdateRedirects(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		ok       bool
	}{
		{giteeLatest, "https://foruda.gitee.com/attach_file/1/test", true},
		{githubFiles, "https://release-assets.githubusercontent.com/file", true},
		{giteeLatest, "https://gitee.com.evil.invalid/", false},
		{giteeLatest, "https://github.com/file", false},
		{githubFiles, "https://gitee.com/file", false},
		{githubFiles, "http://github.com/file", false},
		{giteeLatest, "https://gitee.com:8888/path", false},
	} {
		from, _ := http.NewRequest("GET", tc.from, nil)
		to, _ := http.NewRequest("GET", tc.to, nil)
		if (checkRedirect(to, []*http.Request{from}) == nil) != tc.ok {
			t.Error(tc)
		}
	}
}
