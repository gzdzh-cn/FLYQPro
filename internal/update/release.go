package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

//go:embed release.pub
var publicKey string

type Asset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type Manifest struct {
	// Selected only after signature verification. Never accepted from JSON.
	gitee   bool
	Version string           `json:"version"`
	Notes   string           `json:"notes"`
	Assets  map[string]Asset `json:"assets"`
}

func platform() string                       { return runtime.GOOS + "-" + runtime.GOARCH }
func (m Manifest) Asset() Asset              { return m.Assets[platform()] }
func (m Manifest) Newer(current string) bool { return semver.Compare("v"+m.Version, "v"+current) > 0 }
func stableVersion(v string) bool {
	return semver.IsValid("v"+v) && strings.Count(v, ".") == 2 && !strings.ContainsAny(v, "+-")
}

func verifyManifest(b, sig, key []byte, platform string) (Manifest, error) {
	var m Manifest
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, b, sig) {
		return m, errors.New("更新清单签名无效")
	}
	if json.Unmarshal(b, &m) != nil || !stableVersion(m.Version) {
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
