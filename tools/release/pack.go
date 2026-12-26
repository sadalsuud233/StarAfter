package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var managed = []string{"install.ps1", "install.sh", "README.md", "README.zh-CN.md", "INSTALL.md", "docs/development.md", "docs/signing.md"}
var releaseVersion = regexp.MustCompile(`\bv[0-9]+\.[0-9]+\.[0-9]+\b`)

func checkVersion(v string, sync bool) error {
	for _, file := range managed {
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		next, err := pinned(raw, v, file)
		if err != nil {
			return err
		}
		if bytes.Equal(raw, next) {
			continue
		}
		if !sync {
			return fmt.Errorf("%s differs from VERSION, run go generate .", file)
		}
		if err = os.WriteFile(file, next, 0644); err != nil {
			return err
		}
	}
	return nil
}
func pinned(raw []byte, v, file string) ([]byte, error) {
	if !releaseVersion.Match(raw) {
		return nil, fmt.Errorf("missing version marker in %s", file)
	}
	return releaseVersion.ReplaceAllLiteral(raw, []byte("v"+v)), nil
}

// Package only indexed project files and this build's explicit targets.
// The outer manifest also covers the ZIP, so it cannot itself go inside it.
func bundle(out, v string, names []string, inner string) error {
	files, err := exec.Command("git", "ls-files", "-z").Output()
	if err != nil {
		return fmt.Errorf("package from a Git checkout: %w", err)
	}
	list := strings.Split(strings.TrimSuffix(string(files), "\x00"), "\x00")
	if !bytes.Contains(files, []byte("VERSION\x00")) {
		return fmt.Errorf("VERSION must be tracked before packaging")
	}

	prefix := "StarAfter-v" + v
	source := filepath.Join(out, prefix+"-source.zip")
	if err = writeZip(source, out, list, nil, ""); err != nil {
		return err
	}
	file := prefix + "-full.zip"
	if err = writeZip(filepath.Join(out, file), out, list, names, inner); err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(out, file))
	if err != nil {
		return err
	}
	outer := fmt.Sprintf("%s%x  %s\n", inner, sha256.Sum256(raw), file)
	return os.WriteFile(filepath.Join(out, "SHA256SUMS"), []byte(outer), 0644)
}

func writeZip(path, out string, files, names []string, inner string, proof ...[]byte) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if e := f.Close(); err == nil {
			err = e
		}
	}()
	z := zip.NewWriter(f)
	add := func(n string, b []byte, executable bool) error {
		h := &zip.FileHeader{Name: "StarAfter/" + n, Method: zip.Deflate}
		if executable {
			h.SetMode(0755)
		} else {
			h.SetMode(0644)
		}
		w, e := z.CreateHeader(h)
		if e != nil {
			return e
		}
		_, e = w.Write(b)
		return e
	}
	for _, n := range files {
		if !filepath.IsLocal(n) || strings.HasPrefix(n, "dist/") || strings.HasPrefix(n, ".work/") {
			return fmt.Errorf("unexpected source path %q", n)
		}
		info, e := os.Lstat(n)
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular file: %q", n)
		}
		b, e := os.ReadFile(n)
		if e != nil {
			return e
		}
		if e = add(n, b, n == "install.sh"); e != nil {
			return e
		}
	}
	for _, name := range names {
		b, e := os.ReadFile(filepath.Join(out, name))
		if e != nil {
			return e
		}
		if !strings.Contains(inner, fmt.Sprintf("%x  %s\n", sha256.Sum256(b), name)) {
			return fmt.Errorf("changed executable %q", name)
		}
		if e = add("dist/"+name, b, true); e != nil {
			return e
		}
	}
	if inner != "" {
		if err = add("dist/SHA256SUMS", []byte(inner), false); err != nil {
			return err
		}
	}
	if len(proof) > 0 {
		if err = add("dist/signature.json", proof[0], false); err != nil {
			return err
		}
	}
	return z.Close()
}
