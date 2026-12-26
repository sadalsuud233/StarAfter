package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"starafter/internal/local"
)

func fixture(t *testing.T) (Options, string, string, string) {
	t.Helper()
	o := sandbox(t)
	exe := binary(o.Home)
	curr, old, older := []byte("active"), []byte("last"), []byte("earlier")
	m := manifest{Version: 1, Release: "0.1.3", Files: map[string]record{exe: {Kind: "binary", Digest: digest(curr)}},
		Retired: []retired{{digest(old), "0.1.2"}, {digest(older), "0.1.1"}}}
	buf, _ := json.Marshal(m)
	rollback, extra, unknown := previous(exe, digest(old)), previous(exe, digest(older)), filepath.Join(filepath.Dir(exe), "starafter-v0.1.0.bak")
	for path, b := range map[string][]byte{exe: curr, rollback: old, extra: older, unknown: []byte("manual")} {
		if e := local.Atomic(path, b, 0755); e != nil {
			t.Fatal(e)
		}
	}
	if e := local.Atomic(filepath.Join(o.Home, ".starafter", "install.json"), buf, 0600); e != nil {
		t.Fatal(e)
	}
	return o, rollback, extra, unknown
}

func TestCleanupPreviewAndRetention(t *testing.T) {
	o, rollback, extra, unknown := fixture(t)
	o.DryRun = true
	o.Confirm = func(string) bool { t.Fatal("unexpected prompt"); return true }
	r, e := o.Cleanup(t.Context())
	if e != nil || r.Reclaimable != 7 || r.Removed != 0 || len(r.Files) != 3 {
		t.Fatal(r, e)
	}
	if _, e = os.Stat(extra); e != nil {
		t.Fatal(e)
	}
	o.DryRun = false
	r, e = o.cleanupLocked(false)
	if e != nil || r.Removed != 7 {
		t.Fatal(r, e)
	}
	missing(t, extra)
	for _, n := range []string{rollback, unknown, binary(o.Home)} {
		if _, e := os.Stat(n); e != nil {
			t.Fatal(e)
		}
	}
	o.Confirm = func(s string) bool { return strings.Contains(s, filepath.Base(unknown)) }
	r, e = o.Cleanup(t.Context())
	if e != nil || r.Removed != 6 {
		t.Fatal(r, e)
	}
	missing(t, unknown)
	if b, _ := os.ReadFile(rollback); string(b) != "last" {
		t.Fatal("rollback lost")
	}
}

func TestCleanupConservative(t *testing.T) {
	o, rollback, extra, unknown := fixture(t)
	// The most recent remaining usable copy must be retained, even if older.
	if e := os.Remove(rollback); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(rollback, []byte("replaced"), 0755); e != nil {
		t.Fatal(e)
	}
	forged := previous(binary(o.Home), digest([]byte("foreign")))
	if e := os.WriteFile(forged, []byte("foreign"), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(unknown+".txt", []byte("unrelated"), 0600); e != nil {
		t.Fatal(e)
	}
	o.Confirm = func(s string) bool {
		if strings.Contains(s, filepath.Base(unknown)) {
			if e := os.WriteFile(unknown, []byte("new file"), 0600); e != nil {
				t.Fatal(e)
			}
			return true
		}
		return false
	}
	r, e := o.Cleanup(t.Context())
	if e != nil || r.Removed != 0 || len(r.Files) != 4 {
		t.Fatal(r, e)
	}
	for _, f := range []string{extra, unknown, forged, rollback, unknown + ".txt"} {
		if _, e := os.Stat(f); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.WriteFile(binary(o.Home), []byte("changed"), 0755); e != nil {
		t.Fatal(e)
	}
	if _, e := o.Cleanup(t.Context()); e == nil {
		t.Fatal("corrupt active copy accepted")
	}
}
func TestCleanupNeverFollowsLinks(t *testing.T) {
	o, _, extra, unknown := fixture(t)
	if e := os.Remove(extra); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(unknown, extra); e != nil {
		t.Skip("symlinks unavailable")
	}
	r, e := o.Cleanup(t.Context())
	if e != nil || r.Removed != 0 || len(r.Files) != 2 {
		t.Fatal(r, e)
	}
	if st, e := os.Lstat(extra); e != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatal(e)
	}
}
func TestCleanupRunningImage(t *testing.T) {
	path, e := os.Executable()
	if e != nil || !inUse(path) {
		t.Fatal("running image must be retained", e)
	}
}
func TestPreserveAndRemember(t *testing.T) {
	o, rollback, _, _ := fixture(t)
	m, e := installed(o.Home)
	if e != nil {
		t.Fatal(e)
	}
	c := change{binary(o.Home), []byte("active"), []byte("new"), 0755}
	o.remember(&m, "0.1.3", c)
	if len(m.Retired) != 3 || m.Retired[0].Digest != digest(c.before) {
		t.Fatal(m.Retired)
	}
	if e := preserve(c); e != nil {
		t.Fatal(e)
	}
	if e := preserve(c); e != nil {
		t.Fatal(e)
	}
	path := previous(c.path, digest(c.before))
	if e := os.WriteFile(path, []byte("other"), 0755); e != nil {
		t.Fatal(e)
	}
	if e := preserve(c); e == nil {
		t.Fatal("overwrote unknown file")
	}
	if b, _ := os.ReadFile(rollback); string(b) != "last" {
		t.Fatal("oldest valid backup lost")
	}
}
