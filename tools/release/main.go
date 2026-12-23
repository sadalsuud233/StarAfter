// Build static release binaries and a checksum manifest. No network
// publishing happens here. Run from the repository root.
package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	version := flag.String("version", "0.1.1", "release version")
	out := flag.String("out", "dist", "destination directory")
	flag.Parse()
	v := strings.TrimPrefix(*version, "v")
	id := os.Getenv("STARAFTER_CLIENT_ID")
	if !regexp.MustCompile(`^\d+\.\d+\.\d+([.-][a-zA-Z0-9.-]+)?$`).MatchString(v) || !regexp.MustCompile(`^[a-zA-Z0-9_.-]*$`).MatchString(id) {
		panic("invalid version or client ID")
	}
	must(os.MkdirAll(*out, 0755))
	ld := "-s -w -X main.version=" + v
	if id != "" {
		ld += " -X starafter/internal/github.ClientID=" + id
	}
	var sums strings.Builder
	for _, system := range []string{"windows", "darwin", "linux"} {
		for _, arch := range []string{"amd64", "arm64"} {
			name := "starafter-" + system + "-" + arch
			if system == "windows" {
				name += ".exe"
			}
			fmt.Println(name)
			file := filepath.Join(*out, name)
			cmd := exec.Command("go", "build", "-buildvcs=false", "-trimpath", "-ldflags", ld, "-o", file, "./cmd/starafter")
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+system, "GOARCH="+arch)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			must(cmd.Run())
			raw, err := os.ReadFile(file)
			must(err)
			fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(raw), name)
		}
	}
	must(os.WriteFile(filepath.Join(*out, "SHA256SUMS"), []byte(sums.String()), 0644))
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
