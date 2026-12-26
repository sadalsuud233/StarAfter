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
	"starafter/internal/update"
)

func main() {
	product := flag.String("product", "starafter", "starafter | key-manager | release-assistant")
	catalog := flag.String("catalog", "", "offline signed catalog")
	platform := flag.String("platform", "", "windows | linux | darwin")
	signed := flag.Bool("sign", false, "sign a platform release")
	version := flag.String("version", "", "expected tag (must match VERSION)")
	check := flag.Bool("check", false, "check pinned versions without building")
	syncVersion := flag.Bool("sync", false, "synchronize install scripts and documentation from VERSION")
	out := flag.String("out", "dist", "destination directory")
	flag.Parse()
	v := starafter.Version()
	seed := os.Getenv("STARAFTER_SIGNING_SEED")
	must(os.Unsetenv("STARAFTER_SIGNING_SEED"))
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
	if *product != "starafter" && *product != "key-manager" && *product != "release-assistant" {
		must(update.Invalid)
	}
	if *product != "starafter" && *platform == "" {
		must(fmt.Errorf("select a platform for maintainer tools"))
	}
	must(os.MkdirAll(*out, 0755))
	ld := "-s -w"
	if id != "" {
		ld += " -X starafter/internal/github.ClientID=" + id
	}
	var sums strings.Builder
	var names []string
	if *signed && *platform == "" {
		must(fmt.Errorf("sign each platform separately"))
	}
	for _, system := range []string{"windows", "linux", "darwin"} {
		if *platform != "" && *platform != system {
			continue
		}
		for _, arch := range []string{"amd64", "arm64"} {
			name := update.Program(*product, system, arch)
			fmt.Println(name)
			names = append(names, name)
			file := filepath.Join(*out, name)
			cmd := exec.Command("go", "build", "-buildvcs=false", "-trimpath", "-ldflags", ld, "-o", file, "./cmd/"+*product)
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+system, "GOARCH="+arch)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			must(cmd.Run())
			raw, err := os.ReadFile(file)
			must(err)
			fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(raw), name)
		}
	}
	if len(names) == 0 {
		must(fmt.Errorf("invalid platform"))
	}
	if *signed {
		must(signPlatform(*out, v, *platform, *product, names, sums.String(), seed, *catalog))
		return
	}
	if *platform != "" {
		name := update.ProductBundle(*product, v, *platform)
		docs := []string{"LICENSE", "THIRD_PARTY_NOTICES.txt", "VERSION"}
		if *product != "starafter" {
			docs = append(docs, "docs/maintainer.md", "docs/maintainer.zh-CN.md")
		}
		must(writeZip(filepath.Join(*out, name), *out, docs, names, sums.String()))
		b, err := os.ReadFile(filepath.Join(*out, name))
		must(err)
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(b), name)
		must(os.WriteFile(filepath.Join(*out, "SHA256SUMS-"+update.Target(*product, *platform)), []byte(sums.String()), 0644))
		return
	}
	must(bundle(*out, v, names, sums.String()))
}
func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}
