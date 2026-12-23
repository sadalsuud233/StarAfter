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
