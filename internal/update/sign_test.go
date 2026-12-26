package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func reviewed(root, key ed25519.PrivateKey, tr Trust, m Manifest) (Signed, error) {
	s, e := Sign(key, tr, m)
	if e != nil {
		return s, e
	}
	c, e := Endorse(root, Review{Entries: []Entry{s.Entry()}})
	s.History = &c
	return s, e
}
func fixture(t *testing.T) (ed25519.PrivateKey, ed25519.PrivateKey, Trust) {
	t.Helper()
	orig, policy := Root, initial
	t.Cleanup(func() { Root, initial = orig, policy })
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	Root = encode(pub)
	p, k, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	tr := Authorize(key, Policy{Epoch: 1, From: time.Now().Unix() - 15, Publisher: encode(p), Until: time.Now().Add(time.Hour).Unix()})
	initial, _ = json.Marshal(tr)
	return key, k, tr
}
func TestTrustPolicy(t *testing.T) {
	key, k, tr := fixture(t)
	m := Manifest{"1.0.0", "linux", 1, map[string]string{"a": "b"}}
	s, e := reviewed(key, k, tr, m)
	if e != nil || s.Verify(tr, "1.0.0", "linux") != nil {
		t.Fatal(e)
	}
	if s.Verify(tr, "1.0.0", "windows") == nil || s.Verify(tr, "2.0.0", "linux") == nil {
		t.Fatal("substitution")
	}
	p, nk, _ := ed25519.GenerateKey(rand.Reader)
	next := Authorize(key, Policy{Epoch: 2, From: tr.Policy.From, Publisher: encode(p), Until: tr.Policy.Until, Revoked: []string{tr.Policy.Publisher}})
	if s.Verify(next, "1.0.0", "linux") == nil {
		t.Fatal("revoked publisher accepted")
	}
	m.Epoch = 2
	if _, e = Sign(k, next, m); e == nil {
		t.Fatal("wrong signing key")
	}
	fresh, e := reviewed(key, nk, next, m)
	if e != nil || fresh.Verify(tr, "1.0.0", "linux") != nil {
		t.Fatal("rotation", e)
	}
	fresh.Manifest.SHA256["a"] = "other"
	if fresh.Verify(next, "1.0.0", "linux") == nil {
		t.Fatal("changed digest accepted")
	}
	for _, bad := range []Policy{{Epoch: 3, Publisher: encode(p)}, {Epoch: 4, Publisher: encode(p), Until: tr.Policy.Until, Revoked: []string{encode(p)}}, {Epoch: 2, Publisher: Root, Until: tr.Policy.Until}} {
		if Authorize(key, bad).Valid(Root) {
			t.Fatal("bad trust accepted")
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "trust")
	if remember(t.Context(), path, next) != nil || remember(t.Context(), path, tr) == nil {
		t.Fatal("trust rollback")
	}
}
func TestUpgradeBundle(t *testing.T) {
	root, k, tr := fixture(t)
	name := Asset(runtime.GOOS, runtime.GOARCH)
	raw := []byte("test only")
	m := Manifest{"1.1.1", runtime.GOOS, 1, map[string]string{name: Hash(raw), "VERSION": Hash([]byte("1.1.1"))}}
	signature, e := reviewed(root, k, tr, m)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(signature)
	pack := func(data, ver []byte, extra bool) []byte {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		for n, d := range map[string][]byte{"dist/signature.json": b, "dist/" + name: data, "VERSION": ver} {
			w, _ := z.Create("StarAfter/" + n)
			w.Write(d)
		}
		if extra {
			z.Create("StarAfter/dist/" + name)
		}
		if e := z.Close(); e != nil {
			t.Fatal(e)
		}
		return buf.Bytes()
	}
	good := pack(raw, []byte("1.1.1"), false)
	for _, wrong := range [][]byte{pack(nil, []byte("1.1.1"), false), pack(raw, nil, false), pack(raw, []byte("1.1.1"), true), good[:18]} {
		if _, _, err := unpack(wrong, tr, "", runtime.GOOS, runtime.GOARCH); err == nil {
			t.Fatal("bad ZIP")
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "test.zip")
	if e = os.WriteFile(path, good, 0600); e != nil {
		t.Fatal(e)
	}
	for _, current := range []string{"0.5.0", "1.1.1", "2.0.0"} {
		e = Upgrade(t.Context(), dir, current, path, false, true, io.Discard, "en")
		if (e == nil) != (current == "0.5.0") {
			t.Fatal(current, e)
		}
	}
	if _, e = os.Stat(filepath.Join(dir, ".starafter")); !os.IsNotExist(e) {
		t.Fatal("check wrote state")
	}
}
func TestVersionAndSources(t *testing.T) {
	if !Newer("0.10.0", "0.9.9") {
		t.Fatal("version ordering")
	}
	for _, s := range []string{"2.0.0-rc1", "v2.0.0", "02.0.0", "2.0.0+build", "2.0.0/..", "1.2.3\n"} {
		if Stable(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"https://evil.example.org", "http://github.com/sadalsuud233/StarAfter/releases/download/a", "https://github.com/other/repo/releases/download/a", "https://a@objects.githubusercontent.com/x", "https://github.com:443/foo", "https://objects.githubusercontent.com.invalid/foo"} {
		u, _ := url.Parse(s)
		if allowed(u) {
			t.Fatal(s)
		}
	}
}
func TestOnlineCheckOfflineTransport(t *testing.T) {
	root, k, tr := fixture(t)
	sys := runtime.GOOS
	version := "2.0.0"
	m := Manifest{version, sys, 1, map[string]string{Bundle(version, sys): Hash([]byte("archive"))}}
	sig, e := reviewed(root, k, tr, m)
	if e != nil {
		t.Fatal(e)
	}
	proof, _ := json.Marshal(sig)
	for _, scenario := range []string{"check", "prerelease", "wrong-hash", "unsigned", "downgrade"} {
		home := t.TempDir()
		if runtime.GOOS == "windows" && scenario == "wrong-hash" {
			// Windows can report a nonempty directory briefly after deleting
			// the policy cache. Only remove the two known files in this fixture.
			t.Cleanup(func() {
				dir := filepath.Join(home, ".starafter")
				for _, file := range []string{"trust.json", "trust.json.lock"} {
					if err := os.Remove(filepath.Join(dir, file)); err != nil && !os.IsNotExist(err) {
						t.Error(err)
					}
				}
				deadline := time.Now().Add(time.Second)
				for {
					err := os.Remove(dir)
					if err == nil || os.IsNotExist(err) {
						return
					}
					if time.Now().After(deadline) {
						t.Error(err)
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
			})
		}
		requests := 0
		mock := func(ctx context.Context, s string, max int64) ([]byte, error) {
			u, _ := url.Parse(s)
			if !allowed(u) {
				t.Fatal(s)
			}
			requests++
			switch {
			case strings.HasSuffix(s, "trust.json"):
				return initial, nil
			case strings.HasSuffix(s, "latest"):
				meta, _ := json.Marshal(map[string]any{"tag_name": "v" + version, "prerelease": scenario == "prerelease"})
				return meta, nil
			case strings.HasSuffix(s, ".sig.json"):
				if scenario == "unsigned" {
					return []byte("{}"), nil
				}
				return proof, nil
			case strings.HasSuffix(s, ".zip"):
				return []byte("bad"), nil
			}
			t.Fatal(s)
			return nil, nil
		}
		current := "1.2.0"
		if scenario == "downgrade" {
			current = "3.0.0"
		}
		err := upgrade(t.Context(), home, current, "", false, scenario != "wrong-hash", io.Discard, "en", mock)
		if (err == nil) != (scenario == "check") {
			t.Fatal(scenario, err)
		}
		if scenario == "check" && requests != 3 || scenario == "wrong-hash" && requests != 4 {
			t.Fatal(scenario, requests)
		}
	}
}
