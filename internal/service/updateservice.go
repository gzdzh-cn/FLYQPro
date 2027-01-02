package service

import (
	"context"
	"encoding/json"
	"errors"
	"flyqpro/internal/chat"
	"flyqpro/internal/update"
	"flyqpro/internal/version"
	"github.com/wailsapp/wails/v3/pkg/application"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

type UpdateSettings struct {
	Auto      bool   `json:"auto"`
	LastCheck int64  `json:"lastCheck"`
	Skip      string `json:"skip"`
}
type UpdateInfo struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
	Notes     string `json:"notes"`
	Size      int64  `json:"size"`
}
type UpdateService struct {
	mu      sync.Mutex
	app     *application.App
	chat    *ChatService
	dir     string
	prefs   UpdateSettings
	release update.Manifest
	path    string
	cancel  context.CancelFunc
	busy    bool
}

func NewUpdateService(app *application.App, chatSvc *ChatService) *UpdateService {
	s := &UpdateService{app: app, chat: chatSvc, dir: filepath.Join(chat.AppDataDir(), "updates"), prefs: UpdateSettings{Auto: true}}
	if b, err := os.ReadFile(filepath.Join(s.dir, "settings.json")); err == nil {
		if json.Unmarshal(b, &s.prefs) != nil {
			s.prefs = UpdateSettings{}
		}
	}
	return s
}
func (s *UpdateService) save(p UpdateSettings) error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, "prefs-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), filepath.Join(s.dir, "settings.json")); err != nil {
		return err
	}
	s.prefs = p
	return nil
}
func (s *UpdateService) GetUpdateSettings() UpdateSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.prefs
}
func (s *UpdateService) SaveUpdateSettings(auto bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.prefs
	p.Auto = auto
	return s.save(p)
}
func (s *UpdateService) SkipUpdate() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.prefs
	p.Skip = s.release.Version
	return s.save(p)
}
func (s *UpdateService) ReportReady() { update.MarkReady() }
func (s *UpdateService) begin() error {
	if s.busy {
		return errors.New("另一项更新任务正在进行")
	}
	s.busy = true
	return nil
}
func (s *UpdateService) end() { s.mu.Lock(); s.busy = false; s.cancel = nil; s.mu.Unlock() }
func (s *UpdateService) CheckForUpdates(manual bool) (UpdateInfo, error) {
	s.mu.Lock()
	var info UpdateInfo
	if !manual && (!s.prefs.Auto || time.Since(time.Unix(s.prefs.LastCheck, 0)) < 24*time.Hour) {
		s.mu.Unlock()
		return info, nil
	}
	if err := s.begin(); err != nil {
		s.mu.Unlock()
		return info, err
	}
	defer s.end()
	p := s.prefs
	p.LastCheck = time.Now().Unix()
	err := s.save(p)
	s.mu.Unlock()
	if err != nil {
		return info, err
	}
	m, err := update.Latest(s.app.Context())
	if err != nil {
		return info, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.path = ""
	s.release = m
	if !manual && (!s.prefs.Auto || s.prefs.Skip == m.Version) {
		return info, nil
	}
	return UpdateInfo{Available: m.Newer(version.AppVersion), Version: m.Version, Notes: m.Notes, Size: m.Asset().Size}, nil
}
func (s *UpdateService) DownloadUpdate() error {
	s.mu.Lock()
	if !s.release.Newer(version.AppVersion) {
		s.mu.Unlock()
		return errors.New("请先检查更新")
	}
	if err := s.begin(); err != nil {
		s.mu.Unlock()
		return err
	}
	defer s.end()
	ctx, cancel := context.WithTimeout(s.app.Context(), 20*time.Minute)
	defer cancel()
	m := s.release
	s.cancel = cancel
	s.path = ""
	s.mu.Unlock()
	path, err := m.Download(ctx, filepath.Join(s.dir, m.Version), func(n int64) { s.app.Event.Emit("update:progress", n) })
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.path = path
	s.mu.Unlock()
	return nil
}
func (s *UpdateService) CancelUpdate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}
func (s *UpdateService) InstallUpdate() error {
	s.mu.Lock()
	if s.path == "" || !s.release.Newer(version.AppVersion) {
		s.mu.Unlock()
		return errors.New("请重新下载更新")
	}
	if err := s.begin(); err != nil {
		s.mu.Unlock()
		return err
	}
	defer s.end()
	path, m := s.path, s.release
	s.mu.Unlock()
	busy := func() bool { return s.chat.GetActiveTransferCount() > 0 || s.chat.engine.IsAttachmentMigrationActive() }
	if busy() {
		return update.ErrBusy
	}
	if err := m.Asset().Check(path); err != nil {
		return err
	}
	if err := update.Install(path, m.Version, busy); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		// Release the WebView binding without waiting inside it for the UI
		// thread to tear down the same WebView. NSIS waits for us to exit.
		s.mu.Lock()
		s.path = ""
		s.mu.Unlock()
		// Transfers may have started while Windows was asking for elevation.
		if busy() {
			return errors.New("安装向导已启动。请等待传输或迁移结束，从系统托盘退出飞秋Pro，再继续安装")
		}
		application.InvokeAsync(s.app.Quit)
	} else {
		s.app.Quit()
	}
	return nil
}
