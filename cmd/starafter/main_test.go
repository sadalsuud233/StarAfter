package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestDemo(t *testing.T) {
	for _, tc := range []struct{ lang, reply, want string }{
		{"zh", "y\n", "已为 example/hello 点亮 Star"}, {"en", "yes\n", "Starred example/hello."}, {"zh", "\n", ""}, {"en", "never\n", ""},
	} {
		t.Setenv("STARAFTER_LANG", tc.lang)
		var b bytes.Buffer
		if err := run(t.Context(), []string{"demo"}, strings.NewReader(tc.reply), &b); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), tc.want) || (tc.want == "" && strings.Contains(b.String(), "⭐")) {
			t.Fatal(b.String())
		}
	}
}
func TestForkDemo(t *testing.T) {
	t.Setenv("STARAFTER_LANG", "zh")
	for reply, want := range map[string]string{"f\n": "已为 example/hello", "u\n": "已为 original/hello", "yes\n": "", "m\n": "", "\n": ""} {
		var b bytes.Buffer
		if err := run(t.Context(), []string{"demo", "--fork", "--moved"}, strings.NewReader(reply), &b); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), "previous/hello → example/hello") || !strings.Contains(b.String(), want) || (want == "" && strings.Contains(b.String(), "已为")) {
			t.Error(b.String())
		}
	}
}

func TestNoImplicitWrite(t *testing.T) {
	t.Setenv("WSL_DISTRO_NAME", "")
	var b bytes.Buffer
	if err := run(t.Context(), []string{"report", "--repo", "a/b", "--action", "install", "--outcome", "cancelled", "--requested", "--source", "user"}, strings.NewReader(""), &b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "skipped") {
		t.Fatal(b.String())
	}
	if err := run(t.Context(), []string{"report", "--requested", "--repo", "a/b"}, strings.NewReader(""), &b); err == nil {
		t.Fatal("no success signal")
	}
}
