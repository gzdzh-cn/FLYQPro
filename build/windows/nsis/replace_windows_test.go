package nsis

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Exercise the actual installer function without elevation, registry changes,
// WebView2 installation or access to a real FlyQPro process.
func TestWindowsReplacement(t *testing.T) {
	compiler, err := exec.LookPath("makensis")
	if err != nil {
		compiler = filepath.Join(os.Getenv("ProgramFiles(x86)"), "NSIS", "makensis.exe")
		if _, err := os.Stat(compiler); err != nil {
			t.Skip("NSIS is not installed")
		}
	}
	root := t.TempDir()
	mutex := fmt.Sprintf("FlyQTest-%d", os.Getpid())
	output := filepath.Join(root, "replacement-test.exe")
	// The fixture itself is the payload. Never run the installed file.
	cmd := exec.Command(compiler, "/V2", "/DFLYQ_MUTEX="+mutex, "/DOUTPUT="+output, "replace.nsi")
	cmd.Dir = "testdata"
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	payload, err := os.ReadFile("testdata/replace.nsi")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"fresh", "replace", "running", "locked", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			dir := filepath.Join(root, "飞秋 测试 "+mode)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(dir, "飞秋Pro.exe")
			if mode != "fresh" {
				if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var release func()
			switch mode {
			case "running":
				h, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(mutex))
				if err != nil {
					t.Fatal(err)
				}
				release = func() { windows.CloseHandle(h) }
			case "locked", "timeout":
				h, err := windows.CreateFile(windows.StringToUTF16Ptr(target), windows.GENERIC_READ,
					windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
				if err != nil {
					t.Fatal(err)
				}
				release = func() { windows.CloseHandle(h) }
			}
			defer func() {
				if release != nil {
					release()
				}
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			installer := exec.CommandContext(ctx, output, "/S")
			installer.Env = append(os.Environ(), "FLYQ_TEST_DIR="+dir)
			if err := installer.Start(); err != nil {
				t.Fatal(err)
			}
			if release != nil && mode != "timeout" {
				// Wait for extraction, then hold the lock across a retry interval.
				for deadline := time.Now().Add(8 * time.Second); ; time.Sleep(50 * time.Millisecond) {
					if entries, _ := os.ReadDir(dir); len(entries) > 1 {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("installer did not stage the new file")
					}
				}
				time.Sleep(500 * time.Millisecond)
				if b, err := os.ReadFile(target); err != nil || string(b) != "original" {
					t.Fatal("changed original before release", err)
				}
				release()
				release = nil
			}
			err := installer.Wait()
			if ctx.Err() != nil || (err != nil) != (mode == "timeout") {
				t.Fatal("unexpected installer result", err, ctx.Err())
			}
			want := string(payload)
			if mode == "timeout" {
				want = "original"
			}
			if b, err := os.ReadFile(target); err != nil || string(b) != want {
				t.Fatal("unexpected installed content", err)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
				t.Fatal("unexpected installation files", entries, err)
			}
		})
	}
}
