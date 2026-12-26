package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestAgentGuard(t *testing.T) {
	for _, args := range [][]string{{"history", "clear"}, {"history", "restore", "selected"}, {"reminders", "off"}, {"login"}, {"logout"}, {"uninstall"}} {
		var out bytes.Buffer
		err := dispatch(t.Context(), append(args, "--json"), strings.NewReader("yes\n"), &out)
		if err != errJSON || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "confirmation_required") {
			t.Fatal(args, err, out.String())
		}
	}
}
func TestDoctorJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("PATH", home)
	t.Setenv("STARAFTER_STATE_DIR", home)
	for _, lang := range []string{"en", "zh"} {
		t.Setenv("STARAFTER_LANG", lang)
		var out bytes.Buffer
		e := dispatch(t.Context(), []string{"doctor", "--agent", "cursor", "--dry-run", "--json"}, strings.NewReader(""), &out)
		if e != nil || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "cursor") || strings.Contains(out.String(), "claude") {
			t.Fatal(e, out.String())
		}
	}
}
