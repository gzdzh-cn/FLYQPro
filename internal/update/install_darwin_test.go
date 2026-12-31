package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceAndRollback(t *testing.T) {
	for _, success := range []bool{true, false} {
		dir := t.TempDir()
		work := filepath.Join(dir, ".flyqpro-upgrade-test")
		app := filepath.Join(dir, "飞秋 测试.app")
		exe := "Contents/MacOS/FlyQPro"
		create := func(root, content string) {
			path := filepath.Join(root, exe)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0700); err != nil {
				t.Fatal(err)
			}
		}
		create(app, "previous")
		candidate := "#!/bin/sh\nexit 1"
		if success {
			candidate = "#!/bin/sh\ntouch '" + work + "/ready'\nsleep 1"
		}
		create(filepath.Join(work, "next.app"), candidate)
		script := strings.ReplaceAll(replaceScript, "/usr/bin/open", "/usr/bin/true")
		cmd := exec.Command("/bin/sh", "-c", script, "test", "99999999", app, work)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		b, err := os.ReadFile(filepath.Join(app, exe))
		if err != nil {
			t.Fatal(err)
		}
		if (string(b) == candidate) != success || (!success && string(b) != "previous") {
			t.Fatal("unexpected application after upgrade", string(b))
		}
	}
}
