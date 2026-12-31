package update

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	giteeLatest = "https://gitee.com/api/v5/repos/gzdzh_cn/flyqpro/releases/latest"
	giteeFiles  = "https://gitee.com/gzdzh_cn/flyqpro/releases/download/"
	githubFiles = "https://github.com/gzdzh-cn/FLYQPro/releases/"
)

type sources struct {
	client                      *http.Client
	key                         []byte
	primaryTimeout, idleTimeout time.Duration
}

func defaultSources() sources {
	key, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKey))
	return sources{
		client: &http.Client{CheckRedirect: checkRedirect},
		key:    key, primaryTimeout: 6 * time.Second, idleTimeout: 15 * time.Second,
	}
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) > 0 && len(via) <= 8 && u.Scheme == "https" && u.User == nil && (u.Port() == "" || u.Port() == "443") {
		host := u.Hostname()
		switch via[0].URL.Hostname() {
		case "gitee.com":
			if host == "gitee.com" || host == "foruda.gitee.com" {
				return nil
			}
		case "github.com":
			if host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com") {
				return nil
			}
		}
	}
	return errors.New("不可信的更新地址")
}

func (s sources) get(ctx context.Context, address string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		// Exclude the URL, which may contain temporary CDN credentials.
		var e *url.Error
		if errors.As(err, &e) {
			err = e.Err
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errors.New("连接超时")
		}
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("更新服务返回 HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func (s sources) read(ctx context.Context, address string) ([]byte, error) {
	r, err := s.get(ctx, address)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	const limit = 256 << 10
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if len(b) > limit {
		return nil, errors.New("更新信息过大")
	}
	return b, err
}

func (s sources) manifest(ctx context.Context, base string) (Manifest, error) {
	b, err := s.read(ctx, base+"update.json")
	if err != nil {
		return Manifest{}, err
	}
	signature, err := s.read(ctx, base+"update.json.sig")
	if err != nil {
		return Manifest{}, err
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err != nil {
		return Manifest{}, errors.New("更新清单签名格式无效")
	}
	return verifyManifest(b, sig, s.key, platform())
}

func (s sources) gitee(ctx context.Context) (Manifest, error) {
	b, err := s.read(ctx, giteeLatest)
	if err != nil {
		return Manifest{}, err
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if json.Unmarshal(b, &release) != nil || release.Prerelease {
		return Manifest{}, errors.New("没有有效的正式发布版本")
	}
	version, ok := strings.CutPrefix(release.Tag, "v")
	if !ok || !stableVersion(version) {
		return Manifest{}, errors.New("没有有效的正式发布版本")
	}
	names := make(map[string]bool)
	for _, a := range release.Assets {
		names[a.Name] = true
	}
	if !names["update.json"] || !names["update.json.sig"] {
		return Manifest{}, errors.New("缺少更新清单或签名")
	}
	// Build URLs from the validated tag and known filenames, never remote URLs.
	m, err := s.manifest(ctx, giteeFiles+release.Tag+"/")
	if err != nil {
		return Manifest{}, err
	}
	if m.Version != version || !names[m.Asset().Name] {
		return Manifest{}, errors.New("版本不一致或缺少安装包")
	}
	m.gitee = true
	return m, nil
}

func Latest(parent context.Context) (Manifest, error) {
	return defaultSources().latest(parent)
}

func (s sources) latest(parent context.Context) (Manifest, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	primary, stop := context.WithTimeout(ctx, s.primaryTimeout)
	m, first := s.gitee(primary)
	stop()
	if ctx.Err() != nil {
		return Manifest{}, ctx.Err()
	}
	if first == nil {
		return m, nil
	}
	m, err := s.manifest(ctx, githubFiles+"latest/download/")
	if err != nil {
		return Manifest{}, fmt.Errorf("检查更新失败（Gitee：%v，GitHub：%w）", first, err)
	}
	return m, nil
}

func (m Manifest) Download(ctx context.Context, dir string, progress func(int64)) (string, error) {
	return defaultSources().download(ctx, m, dir, progress)
}

func (s sources) download(ctx context.Context, m Manifest, dir string, progress func(int64)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	a := m.Asset()
	file := "v" + m.Version + "/" + a.Name
	var first error
	if m.gitee {
		path, err := s.fetch(ctx, giteeFiles+file, a, dir, progress)
		if err == nil {
			return path, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var local *os.PathError
		if errors.As(err, &local) {
			return "", err
		}
		first = err
		progress(0)
		// A newer GitHub release must never change the user's selected version.
		check, stop := context.WithTimeout(ctx, 30*time.Second)
		other, err := s.manifest(check, githubFiles+"download/v"+m.Version+"/")
		stop()
		if err == nil && (other.Version != m.Version || other.Asset() != a) {
			err = errors.New("两个来源的版本或安装包信息不一致")
		}
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", fmt.Errorf("下载失败（Gitee：%v，GitHub 清单：%w）", first, err)
		}
	}
	path, err := s.fetch(ctx, githubFiles+"download/"+file, a, dir, progress)
	if err == nil {
		return path, nil
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if first != nil {
		return "", fmt.Errorf("下载失败（Gitee：%v，GitHub：%w）", first, err)
	}
	return "", fmt.Errorf("GitHub 下载失败：%w", err)
}

// The timer covers connection setup, redirects and every stalled body read.
// Count actual bytes, independent of progress event throttling.
type idleReader struct {
	io.Reader
	timer *time.Timer
	idle  time.Duration
}

func (r idleReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err != nil {
		r.timer.Stop()
	} else if n > 0 {
		r.timer.Reset(r.idle)
	}
	return n, err
}

func (s sources) fetch(parent context.Context, address string, a Asset, dir string, progress func(int64)) (string, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	timer := time.AfterFunc(s.idleTimeout, cancel)
	defer timer.Stop()
	body, err := s.get(ctx, address)
	var path string
	if err == nil {
		defer body.Close()
		path, err = a.save(ctx, idleReader{body, timer, s.idleTimeout}, dir, progress)
	}
	if err != nil && ctx.Err() != nil && parent.Err() == nil {
		return "", errors.New("下载长时间未收到数据")
	}
	return path, err
}
