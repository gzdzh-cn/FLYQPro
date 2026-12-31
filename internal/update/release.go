package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const source = "https://github.com/gzdzh-cn/FLYQPro/releases/"

//go:embed release.pub
var publicKey string
var client = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	host := req.URL.Hostname()
	if len(via) > 8 || req.URL.Scheme != "https" || !(host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")) {
		return errors.New("不可信的更新地址")
	}
	return nil
}}

type Asset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type Manifest struct {
	Version string           `json:"version"`
	Notes   string           `json:"notes"`
	Assets  map[string]Asset `json:"assets"`
}

func platform() string                       { return runtime.GOOS + "-" + runtime.GOARCH }
func (m Manifest) Asset() Asset              { return m.Assets[platform()] }
func (m Manifest) Newer(current string) bool { return semver.Compare("v"+m.Version, "v"+current) > 0 }
func verifyManifest(b, sig, key []byte, platform string) (Manifest, error) {
	var m Manifest
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, b, sig) {
		return m, errors.New("更新清单签名无效")
	}
	if json.Unmarshal(b, &m) != nil || !semver.IsValid("v"+m.Version) || strings.Count(m.Version, ".") != 2 || strings.ContainsAny(m.Version, "+-") {
		return Manifest{}, errors.New("更新版本无效")
	}
	want := map[string]string{"darwin-arm64": "FlyQPro-macos-arm64.dmg", "darwin-amd64": "FlyQPro-macos-x86_64.dmg", "windows-amd64": "FlyQPro-amd64-installer.exe"}[platform]
	a := m.Assets[platform]
	digest, err := hex.DecodeString(a.SHA256)
	if want == "" || a.Name != want || a.Size < 1 || a.Size > 512<<20 || err != nil || len(digest) != sha256.Size {
		return Manifest{}, errors.New("当前系统没有兼容的安装包")
	}
	return m, nil
}
func get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接 GitHub: %w", err)
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("更新服务返回 %d", resp.StatusCode)
	}
	return resp.Body, nil
}
func Latest(parent context.Context) (Manifest, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	read := func(name string) ([]byte, error) {
		r, err := get(ctx, source+"latest/download/"+name)
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(io.LimitReader(r, 256<<10))
	}
	b, err := read("update.json")
	if err != nil {
		return Manifest{}, err
	}
	s, err := read("update.json.sig")
	if err != nil {
		return Manifest{}, err
	}
	sig, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(string(s)))
	pub, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKey))
	return verifyManifest(b, sig, pub, platform())
}
func (a Asset) Check(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, a.Size+1))
	if err != nil || n != a.Size || hex.EncodeToString(h.Sum(nil)) != a.SHA256 {
		return errors.New("安装包完整性校验失败，请重新下载")
	}
	return nil
}

// Only signed filenames from the platform allowlist reach this function.
func (m Manifest) Download(ctx context.Context, dir string, progress func(int64)) (string, error) {
	a := m.Asset()
	r, err := get(ctx, source+"download/v"+m.Version+"/"+a.Name)
	if err != nil {
		return "", err
	}
	defer r.Close()
	return a.save(ctx, r, dir, progress)
}
func (a Asset) save(ctx context.Context, r io.Reader, dir string, progress func(int64)) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "download-*.part")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	var total int64
	var last time.Time
	buf := make([]byte, 128<<10)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, readErr := r.Read(buf)
		if n > 0 {
			total += int64(n)
			if total > a.Size {
				return "", errors.New("安装包长度异常")
			}
			if _, err := f.Write(buf[:n]); err != nil {
				return "", err
			}
			if total == a.Size || time.Since(last) > 120*time.Millisecond {
				progress(total)
				last = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", readErr
		}
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if err := a.Check(f.Name()); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	target := filepath.Join(dir, a.Name)
	if err := os.Rename(f.Name(), target); err != nil {
		return "", err
	}
	return target, nil
}

var ErrBusy = errors.New("请等待文件传输及附件迁移完成后再安装")
