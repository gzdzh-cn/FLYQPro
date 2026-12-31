package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func TestSignedUpgrade(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	data := []byte("test package")
	a := Asset{Name: "FlyQPro-macos-arm64.dmg", Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
	input := Manifest{Version: "0.1.4", Assets: map[string]Asset{"darwin-arm64": a}}
	raw, _ := json.Marshal(input)
	sig := ed25519.Sign(key, raw)
	m, err := verifyManifest(raw, sig, pub, "darwin-arm64")
	if err != nil || !m.Newer("0.1.3") || m.Newer("0.1.4") || m.Newer("0.1.10") {
		t.Fatal(err, m)
	}
	if _, err = verifyManifest(raw, sig, pub, "darwin-amd64"); err == nil {
		t.Fatal("wrong platform accepted")
	}
	if _, err = verifyManifest(append(raw, 32), sig, pub, "darwin-arm64"); err == nil {
		t.Fatal("unsigned manifest accepted")
	}
	for _, bad := range []string{"0.1.4-beta", "v0.1.5", "../escape", "0.1"} {
		input.Version = bad
		v, _ := json.Marshal(input)
		if _, err = verifyManifest(v, ed25519.Sign(key, v), pub, "darwin-arm64"); err == nil {
			t.Fatal(bad)
		}
	}
	dir := t.TempDir()
	noop := func(int64) {}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = a.save(ctx, bytes.NewReader(data), dir, noop); err == nil {
		t.Fatal("cancel ignored")
	}
	for _, invalid := range [][]byte{data[:4], append(data, 1), bytes.Repeat([]byte("-"), len(data))} {
		if _, err = a.save(context.Background(), bytes.NewReader(invalid), dir, noop); err == nil {
			t.Fatal("bad package accepted")
		}
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatal("partial download leaked")
	}
	path, err := a.save(context.Background(), bytes.NewReader(data), dir, noop)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if a.Check(path) == nil {
		t.Fatal("tamper after download")
	}
}
