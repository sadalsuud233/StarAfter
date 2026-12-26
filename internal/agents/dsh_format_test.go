package agents

import (
	"bytes"
	"strings"
	"testing"
)

func TestManagedDSHDesktopFormatting(t *testing.T) {
	const exe = `C:\My Apps\starafter.exe`
	prefix := []byte("# custom plugin\n- id: other\n  config: {foo: 41}\n")
	suffix := "# other prefs\n- id: next\n"
	p, e := mergePatch(prefix, exe, false, false)
	if e != nil {
		t.Fatal(e)
	}
	formatted := strings.Replace(string(p), "['mcp']", "[ 'mcp' ]\n", 1) + suffix
	for _, nl := range []string{"\n", "\r\n"} {
		input := []byte(strings.ReplaceAll(formatted, "\n", nl))
		actual, e := mergePatch(input, exe, true, false)
		if e != nil || !bytes.Equal(actual, input) {
			t.Fatal("rewrote DSH formatting", e)
		}
		removed, e := mergePatch(input, exe, true, true)
		if e != nil || string(removed) != strings.ReplaceAll(string(prefix)+suffix, "\n", nl) {
			t.Fatal("lost other data", e)
		}
		if _, e = mergePatch(input, exe, false, false); e == nil {
			t.Fatal("unowned block accepted")
		}
	}
	for _, m := range []string{
		strings.Replace(formatted, "[ 'mcp' ]", "[ 'hook' ]", 1),
		strings.Replace(formatted, "command: ", "command: extra-", 1),
		strings.Replace(formatted, "transport: stdio", "transport: http", 1),
		strings.Replace(formatted, "args: ", "env: {X: extra}\n        args: ", 1),
		strings.Replace(formatted, "args: ", "args: &refer ", 1),
		strings.Replace(formatted, "# <<<", "---\n- id: bad\n# <<<", 1),
		formatted + "- id: starafter\n",
		formatted + formatted,
	} {
		for _, rem := range []bool{true, false} {
			if _, e := mergePatch([]byte(m), exe, true, rem); e == nil {
				t.Fatal("modified config accepted")
			}
		}
	}
}
