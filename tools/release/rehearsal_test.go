package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"starafter"
	"starafter/internal/update"
)

// Sign the real candidate binaries when explicitly provided, otherwise use small
// fixtures. All signing material lives in the test process. No production files
// or git index entries are changed.
func TestSignedSuiteRehearsal(t *testing.T) {
	real := os.Getenv("STARAFTER_REHEARSAL_DIR")
	t.Setenv("STARAFTER_TSA_URL", "")
	mustOK := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	write := func(path string, b []byte) {
		t.Helper()
		mustOK(os.MkdirAll(filepath.Dir(path), 0700))
		mustOK(os.WriteFile(path, b, 0600))
	}
	read := func(path string) []byte { t.Helper(); b, e := os.ReadFile(path); mustOK(e); return b }
	v := starafter.Version()
	scratch := t.TempDir()
	if real != "" {
		if !filepath.IsAbs(real) {
			t.Fatal("absolute candidate folder required")
		}
		raw, e := exec.Command("git", "-C", "../..", "ls-files", "-co", "--exclude-standard", "-z").Output()
		mustOK(e)
		for _, path := range strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00") {
			if !filepath.IsLocal(path) || strings.HasPrefix(path, ".") && !strings.HasPrefix(path, ".github/") && path != ".gitignore" && path != ".gitattributes" {
				t.Fatal("unexpected source", path)
			}
			write(filepath.Join(scratch, path), read(filepath.Join("../..", path)))
		}
	}
	t.Chdir(scratch)
	if real == "" {
		for _, n := range []string{"LICENSE", "THIRD_PARTY_NOTICES.txt", "docs/maintainer.md", "docs/maintainer.zh-CN.md"} {
			write(n, []byte(n))
		}
		write("VERSION", []byte(v))
	}
	root, key, e := ed25519.GenerateKey(nil)
	mustOK(e)
	defer clear(key)
	pub, signer, e := ed25519.GenerateKey(nil)
	mustOK(e)
	defer clear(signer)
	enc := base64.StdEncoding.EncodeToString
	old := update.Root
	update.Root = enc(root)
	defer func() { update.Root = old }()
	now := time.Now().Unix()
	policy := update.Authorize(key, update.Policy{Epoch: 1, Publisher: enc(pub), From: now - 60, Until: now + 3600})
	b, e := json.Marshal(policy)
	mustOK(e)
	write("internal/update/root.pub", []byte(update.Root))
	write("internal/update/trust.json", b)
	// Keep Git's index and hooks isolated even if invoked from a hook or a worktree.
	for _, args := range [][]string{{"init", "-q"}, {"-c", "core.autocrlf=false", "-c", "core.safecrlf=false", "add", "--", "."}} {
		cmd := exec.Command("git", args...)
		cmd.Env = []string{}
		for _, env := range os.Environ() {
			if !strings.HasPrefix(strings.ToUpper(env), "GIT_") {
				cmd.Env = append(cmd.Env, env)
			}
		}
		if data, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("fixture git: %v %s", e, data)
		}
	}
	verifier := filepath.Join(scratch, "dist", "verify.exe")
	if real != "" {
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", verifier, "./tools/verify")
		cmd.Env = append(os.Environ(), "GOPROXY=off")
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatal("verification build", string(b), e)
		}
	}
	for _, product := range []string{"starafter", "key-manager", "release-assistant"} {
		for _, sys := range []string{"windows", "linux", "darwin"} {
			target := update.Target(product, sys)
			t.Run(target, func(t *testing.T) {
				out := filepath.Join(scratch, "dist", target)
				dir := filepath.Join(out, "reviews")
				if e := os.MkdirAll(dir, 0700); e != nil {
					t.Fatal(e)
				}
				names := []string{}
				sums := ""
				for _, arch := range []string{"amd64", "arm64"} {
					n := update.Program(product, sys, arch)
					data := []byte(n)
					if real != "" {
						data = read(filepath.Join(real, target, n))
					}
					write(filepath.Join(out, n), data)
					names = append(names, n)
					sums += fmt.Sprintf("%s  %s\n", update.Hash(data), n)
				}
				for step := 0; step < 3; step++ {
					err := signPlatform(out, v, sys, product, names, sums, enc(signer.Seed()), dir)
					if step == 2 {
						if err != nil {
							t.Fatal(err)
						}
						break
					}
					requests, _ := filepath.Glob(filepath.Join(out, "review-*.json"))
					if err == nil || len(requests) != 1 {
						t.Fatalf("expected blocked proof %d: %v %d", step, err, len(requests))
					}
					var review update.Request
					if json.Unmarshal(read(requests[0]), &review) != nil || len(review.Entries) != 1 || review.Check(update.Root, policy) != nil {
						t.Fatal("invalid review")
					}
					catalog, e := update.Endorse(key, review.Review)
					if e != nil {
						t.Fatal(e)
					}
					data, e := json.Marshal(catalog)
					if e != nil {
						t.Fatal(e)
					}
					write(filepath.Join(dir, review.Entries[0].SHA256+".json"), data)
					if e := os.Remove(requests[0]); e != nil {
						t.Fatal(e)
					}
				}
				file := filepath.Join(out, update.ProductBundle(product, v, sys))
				archive, proof := read(file), read(file+".sig.json")
				if err := update.VerifyArchive(update.Root, policy, v, product, sys, archive, proof); err != nil {
					t.Fatal(err)
				}
				if string(read(filepath.Join(out, "SHA256SUMS-"+target))) != sums+update.Hash(archive)+"  "+filepath.Base(file)+"\n" {
					t.Fatal("wrong outer checksum")
				}
				if real != "" {
					cmd := exec.Command(verifier, "-product", product, "-platform", sys, "-version", v, "-file", file)
					if data, e := cmd.CombinedOutput(); e != nil {
						t.Fatalf("CLI verification %v %s", e, data)
					}
				}
				var audit update.Request
				if json.Unmarshal(read(filepath.Join(out, "history-"+target+".json")), &audit) != nil || audit.Check(update.Root, policy) != nil || len(audit.Entries) != 2 {
					t.Fatal("incomplete evidence")
				}
				reviewed, err := update.Endorse(key, audit.Review)
				if err != nil || update.VerifyArchiveWithCatalog(update.Root, policy, v, product, sys, archive, proof, &reviewed) != nil {
					t.Fatal("detached history")
				}
				audit.Entries[0].SHA256 = update.Hash(nil)
				if audit.Check(update.Root, policy) == nil {
					t.Fatal("inconsistent statement")
				}
				conflict, _ := update.Endorse(key, audit.Review)
				if update.VerifyArchiveWithCatalog(update.Root, policy, v, product, sys, archive, proof, &conflict) == nil {
					t.Fatal("conflicting detached proof")
				}
				archive[len(archive)/2] ^= 1
				if update.VerifyArchive(update.Root, policy, v, product, sys, archive, proof) == nil {
					t.Fatal("accepted tampered archive")
				}
			})
		}
	}
}
