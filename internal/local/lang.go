package local

import (
	"os"
	"strings"
)

type Lang string

func Language(override string) Lang {
	for _, s := range []string{override, os.Getenv("STARAFTER_LANG"), os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"), nativeLang()} {
		s = strings.ToLower(s)
		if strings.HasPrefix(s, "zh") || strings.HasPrefix(s, "chinese") {
			return "zh"
		}
		if s != "" && s != "auto" {
			return "en"
		}
	}
	return "en"
}
func (l Lang) Text(en, zh string) string {
	if l == "zh" {
		return zh
	}
	return en
}
