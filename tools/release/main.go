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

	"starafter"
)

func main() {
	version := flag.String("version", "", "expected tag (must match VERSION)")
	check := flag.Bool("check", false, "check pinned versions without building")
	syncVersion := flag.Bool("sync", false, "synchronize install scripts and documentation from VERSION")
	out := flag.String("out", "dist", "destination directory")
	flag.Parse()
	v := starafter.Version()
	id := os.Getenv("STARAFTER_CLIENT_ID")
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(v) || !regexp.MustCompile(`^[a-zA-Z0-9_.-]*$`).MatchString(id) {
		must(fmt.Errorf("invalid VERSION or client ID"))
	}
	if *version != "" && strings.TrimPrefix(*version, "v") != v {
		must(fmt.Errorf("tag %s does not match VERSION %s", *version, v))
	}
	must(checkVersion(v, *syncVersion))
	if *check || *syncVersion {
		fmt.Println("StarAfter v" + v + " OK")
		return
	}
	must(os.MkdirAll(*out, 0755))
	ld := "-s -w"
	if id != "" {
		ld += " -X starafter/internal/github.ClientID=" + id
	}
	var sums strings.Builder
	var names []string
	for _, system := range []string{"windows", "linux"} {
		for _, arch := range []string{"amd64", "arm64"} {
			name := "starafter-" + system + "-" + arch
			if system == "windows" {
				name += ".exe"
			}
			fmt.Println(name)
			names = append(names, name)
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
	must(bundle(*out, v, names, sums.String()))
}
func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}
