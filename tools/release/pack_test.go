package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPins(t *testing.T) {
	input := "https://example.org/releases/download/v0.1.1/StarAfter-v0.1.1-full.zip\r\n"
	next, err := pinned([]byte(input), "1.2.3", "README.md")
	if err != nil || string(next) != strings.ReplaceAll(input, "v0.1.1", "v1.2.3") {
		t.Fatal(string(next), err)
	}
	if _, err = pinned([]byte("missing"), "1.2.3", "install.sh"); err == nil {
		t.Fatal("missing pin accepted")
	}
}
func TestCleanZip(t *testing.T) {
	d := t.TempDir()
	names := []string{"starafter-linux-amd64"}
	if err := os.WriteFile(filepath.Join(d, names[0]), []byte("mock"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "starafter-darwin-arm64"), []byte("excluded"), 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(d, "out.zip")
	sums := fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("mock")), names[0])
	if err := writeZip(file, d, nil, names, sums); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 2 || z.File[0].Name != "StarAfter/dist/"+names[0] || z.File[1].Name != "StarAfter/dist/SHA256SUMS" {
		t.Fatal(z.File)
	}
	if err = writeZip(filepath.Join(d, "bad.zip"), d, nil, names, ""); err == nil {
		t.Fatal("mismatch accepted")
	}
}
