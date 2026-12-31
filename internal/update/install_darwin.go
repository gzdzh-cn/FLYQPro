package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Arguments are separate argv values. Only the running .app can be replaced.
// Launch the new executable directly so we can wait for its own UI-ready signal.
const replaceScript = `
set -u
oldpid=$1
app=$2
work=$3
name=Contents/MacOS/FlyQPro
cd / || exit 1
i=0
while kill -0 "$oldpid" 2>/dev/null; do
  i=$((i+1))
  if [ "$i" -gt 300 ]; then exit 1; fi
  sleep .1
done
/bin/mv "$app" "$work/previous.app" || exit 1
if /bin/mv "$work/next.app" "$app"; then
  FLYQPRO_UPGRADE_TOKEN="${work##*/}" "$app/$name" &
  pid=$!
  i=0
  while kill -0 "$pid" 2>/dev/null; do
    if [ -f "$work/ready" ]; then
      /bin/rm -rf "$work/previous.app"
      /bin/rm -f "$work/ready"
      /bin/rmdir "$work"
      exit 0
    fi
    i=$((i+1))
    if [ "$i" -gt 450 ]; then
      kill -TERM "$pid" 2>/dev/null || true
      sleep 2
      if kill -0 "$pid" 2>/dev/null; then exit 1; fi
      break
    fi
    sleep .1
  done
  /bin/mv "$app" "$work/failed.app" || exit 1
fi
/bin/mv "$work/previous.app" "$app" || exit 1
/usr/bin/open "$app"
`

func bundle() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Ext(app) != ".app" || filepath.Join(app, "Contents/MacOS/FlyQPro") != exe || strings.HasPrefix(app, "/Volumes/") && strings.Contains(app, "/飞秋Pro/") || strings.Contains(app, "/AppTranslocation/") {
		return "", errors.New("请先将飞秋Pro安装到应用程序目录")
	}
	return app, nil
}
func MarkReady() {
	token := os.Getenv("FLYQPRO_UPGRADE_TOKEN")
	if !strings.HasPrefix(token, ".flyqpro-upgrade-") || filepath.Base(token) != token {
		return
	}
	if app, err := bundle(); err == nil {
		f, err := os.OpenFile(filepath.Join(filepath.Dir(app), token, "ready"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err == nil {
			f.Close()
		}
	}
	os.Unsetenv("FLYQPRO_UPGRADE_TOKEN")
}
func manual(path string, why error) error {
	if exec.Command("/usr/bin/open", path).Run() == nil {
		return fmt.Errorf("已打开验证过的安装包，请手动安装（%w）", why)
	}
	return why
}
func Install(path, version string, busy func() bool) error {
	app, err := bundle()
	if err != nil {
		return manual(path, err)
	}
	work, err := os.MkdirTemp(filepath.Dir(app), ".flyqpro-upgrade-")
	if err != nil {
		return manual(path, errors.New("应用程序目录不可写"))
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(work)
		}
	}()
	mount, err := os.MkdirTemp("", "flyqpro-dmg-")
	if err != nil {
		return err
	}
	defer os.Remove(mount)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err = exec.CommandContext(ctx, "/usr/bin/hdiutil", "attach", "-readonly", "-nobrowse", "-mountpoint", mount, path).Run(); err != nil {
		return fmt.Errorf("挂载安装包失败: %w", err)
	}
	defer exec.Command("/usr/bin/hdiutil", "detach", mount).Run()
	next := filepath.Join(work, "next.app")
	if err = exec.CommandContext(ctx, "/usr/bin/ditto", filepath.Join(mount, "飞秋Pro.app"), next).Run(); err != nil {
		return fmt.Errorf("准备新版本失败: %w", err)
	}
	for k, v := range map[string]string{"CFBundleIdentifier": "com.dzh.flyqpro", "CFBundleShortVersionString": version, "CFBundleExecutable": "FlyQPro"} {
		out, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", k, "raw", "-o", "-", filepath.Join(next, "Contents/Info.plist")).Output()
		if err != nil || strings.TrimSpace(string(out)) != v {
			return errors.New("应用程序版本或标识无效")
		}
	}
	if err = exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--deep", "--strict", next).Run(); err != nil {
		return errors.New("应用程序代码签名校验失败")
	}
	if busy() {
		return ErrBusy
	}
	cmd := exec.Command("/bin/sh", "-c", replaceScript, "flyqpro-upgrade", strconv.Itoa(os.Getpid()), app, work)
	if err = cmd.Start(); err != nil {
		return err
	}
	keep = true
	return cmd.Process.Release()
}
