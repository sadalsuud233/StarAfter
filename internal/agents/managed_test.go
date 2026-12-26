package agents

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedCordis(t *testing.T) {
	o := sandbox(t)
	dir := filepath.Join(o.Home, ".dsh")
	files := map[string]record{}
	version := "0.3.0-rc.2"
	if _, e := o.dshRoutes(dir, "", files); e == nil {
		t.Fatal("unknown version")
	}
	list, e := o.dshRoutes(dir, version, files)
	if e != nil || len(list) != 1 || list[0] != filepath.Join(dir, "cordis.patch.yml") {
		t.Fatal(list, e)
	}
	put(t, o, ".dsh/profiles/headless/package.json", `{"name":"dsh-profile-headless","dsh":{"profile":{"bundles":["@deepseek-ai/dsh-base"]}}}`)
	put(t, o, ".dsh/profiles/work/package.json", `{"name":"custom","dsh":{"profile":{"bundles":["local"]}}}`)
	list, e = o.dshRoutes(dir, version, files)
	if e != nil || len(list) != 1 || !strings.Contains(list[0], "headless") {
		t.Fatal(list, e)
	}
	o.Profiles = "work"
	list, e = o.dshRoutes(dir, version, files)
	if e != nil || len(list) != 2 {
		t.Fatal(list, e)
	}
	put(t, o, ".dsh/profiles/work/cordis.patch.yml", "- id: starafter")
	if _, e = o.dshRoutes(dir, version, files); e == nil {
		t.Fatal("duplicate accepted")
	}
}
func TestPatchPreservesOtherEntries(t *testing.T) {
	orig := []byte("# note\n- id: other\n  disabled: true\n")
	b, e := mergePatch(orig, "/bin/test", false, false)
	if e != nil {
		t.Fatal(e)
	}
	again, e := mergePatch(b, "/bin/test", true, false)
	if e != nil || !bytes.Equal(b, again) {
		t.Fatal("non-idempotent")
	}
	removed, e := mergePatch(again, "/bin/test", true, true)
	if e != nil || !bytes.Equal(removed, orig) {
		t.Fatal("changed user data")
	}
	for _, s := range []string{"bad: yaml", "- invalid", "- id: starafter", "[]\n---\n[]"} {
		if _, e := mergePatch([]byte(s), "exe", false, false); e == nil {
			t.Error(s)
		}
	}
}
func TestAuthenticatedBackup(t *testing.T) {
	key := make([]byte, 32)
	rand.Read(key)
	raw := []byte("sentinel-secret")
	enc, e := cryptBackup(key, raw, []byte("id"), false)
	if e != nil || bytes.Contains(enc, raw) {
		t.Fatal(e)
	}
	if _, e = cryptBackup(key, enc, []byte("other"), true); e == nil {
		t.Fatal("wrong id")
	}
	dec, e := cryptBackup(key, enc, []byte("id"), true)
	if e != nil || !bytes.Equal(raw, dec) {
		t.Fatal("round trip")
	}
}
func TestHistoryRetention(t *testing.T) {
	o := sandbox(t)
	for i := 0; i < 8; i++ {
		for _, a := range []string{"claude", "dsh"} {
			if e := o.saveHistory("diagnostic", []string{a}, []Check{{a, "hook", "ok", "ok"}}, nil); e != nil {
				t.Fatal(e)
			}
		}
	}
	for _, a := range []string{"claude", "dsh"} {
		o.Agents = a
		items, e := o.History()
		if e != nil || len(items) != 5 {
			t.Fatal(e, len(items))
		}
	}
	if e := o.ManageHistory(t.Context(), "clear", ""); e != nil {
		t.Fatal(e)
	}
	o.Agents = ""
	if items, _ := o.History(); len(items) != 0 {
		t.Fatal(items)
	}
}
func TestManualMCPConsent(t *testing.T) {
	o := sandbox(t)
	o.Agents = "cursor"
	applyOK(t, o)
	b := get(t, o, ".cursor/mcp.json")
	var m object
	json.Unmarshal([]byte(b), &m)
	m["mcpServers"].(object)["starafter"].(object)["command"] = "do-not-expose"
	raw, _ := json.Marshal(m)
	put(t, o, ".cursor/mcp.json", string(raw))
	o.Repair = true
	asked := false
	o.Confirm = func(q string) bool {
		asked = true
		if strings.Contains(q, "do-not-expose") {
			t.Fatal("value leaked")
		}
		return false
	}
	if _, e := o.plan(os.Stdout); e == nil || !asked {
		t.Fatal("no consent")
	}
	o.Confirm = func(q string) bool { return true }
	if _, e := o.plan(os.Stdout); e != nil {
		t.Fatal(e)
	}
}
