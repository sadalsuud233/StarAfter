package main

import (
	"flag"
	"fmt"
	"os"
	"starafter/internal/update"
	"strings"
)

func main() {
	file := flag.String("file", "", "ZIP")
	platform := flag.String("platform", "", "windows, linux or darwin")
	product := flag.String("product", "starafter", "program")
	tag := flag.String("version", "", "version")
	challenge := flag.String("challenge", "", "publisher readiness check")
	flag.Parse()
	t, e := update.Embedded()
	if e != nil {
		fail()
	}
	if *challenge != "" {
		if !update.Stable(strings.TrimPrefix(*tag, "v")) {
			fail()
		}
		s, err := update.Probe(os.Getenv("STARAFTER_SIGNING_SEED"), *challenge, t)
		if err != nil || !update.CheckProbe(t.Policy.Publisher, *challenge, s) {
			fail()
		}
		fmt.Println(s)
		return
	}
	v := strings.TrimPrefix(*tag, "v")
	raw, e := os.ReadFile(*file)
	side, err := os.ReadFile(*file + ".sig.json")
	if e != nil || err != nil || update.VerifyArchive(update.Root, t, v, *product, *platform, raw, side) != nil {
		fail()
	}
	fmt.Println("Verified / 已核验", v, *product, *platform)
}
func fail() { fmt.Fprintln(os.Stderr, update.Invalid); os.Exit(1) }
