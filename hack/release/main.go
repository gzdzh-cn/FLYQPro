// Command release prepares a release manifest. The signing seed never leaves the keychain or this process.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flyqpro/internal/version"
	"fmt"
	"github.com/zalando/go-keyring"
	"log"
	"os"
	"path/filepath"
)

const service = "com.dzh.flyqpro.release-signing"
const account = "desktop-ed25519-v1"
const pubPath = "internal/update/release.pub"

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: go run ./hack/release init|<asset dir>")
	}
	dir := os.Args[1]
	text, err := keyring.Get(service, account)
	if dir == "init" && errors.Is(err, keyring.ErrNotFound) {
		if _, err := os.Stat(pubPath); !os.IsNotExist(err) {
			log.Fatal("release key already pinned, restore original keychain entry")
		}
		seed := make([]byte, 32)
		_, err = rand.Read(seed)
		check(err)
		check(keyring.Set(service, account, base64.StdEncoding.EncodeToString(seed)))
		text, err = keyring.Get(service, account)
	}
	check(err)
	seed, err := base64.StdEncoding.DecodeString(text)
	check(err)
	if len(seed) != 32 {
		log.Fatal("bad seed length")
	}
	key := ed25519.NewKeyFromSeed(seed)
	pub := []byte(base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)) + "\n")
	if dir == "init" {
		if _, err := os.Stat(pubPath); os.IsNotExist(err) {
			check(os.WriteFile(pubPath, pub, 0644))
		}
	}
	pinned, err := os.ReadFile(pubPath)
	check(err)
	if !bytes.Equal(pinned, pub) {
		log.Fatal("signing key does not match pinned public key")
	}
	if dir == "init" {
		fmt.Println("Public key ready")
		return
	}
	notes, err := os.ReadFile("release-notes-v" + version.AppVersion + ".md")
	check(err)
	var sums bytes.Buffer
	assets := map[string]any{}
	for _, a := range [][2]string{{"darwin-arm64", "FlyQPro-macos-arm64.dmg"}, {"darwin-amd64", "FlyQPro-macos-x86_64.dmg"}, {"windows-amd64", "FlyQPro-amd64-installer.exe"}} {
		b, err := os.ReadFile(filepath.Join(dir, a[1]))
		check(err)
		if len(b) == 0 {
			log.Fatal("empty installer")
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(b))
		assets[a[0]] = map[string]any{"name": a[1], "size": len(b), "sha256": digest}
		fmt.Fprintf(&sums, "%s  %s\n", digest, a[1])
	}
	manifest, err := json.MarshalIndent(map[string]any{"version": version.AppVersion, "notes": string(notes), "assets": assets}, "", "  ")
	check(err)
	write := func(name string, b []byte) { check(os.WriteFile(filepath.Join(dir, name), b, 0644)) }
	write("update.json", manifest)
	write("update.json.sig", []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, manifest))))
	write("SHA256SUMS.txt", sums.Bytes())
}
