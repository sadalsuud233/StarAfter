package agents

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestCleanupDefersLockedCopy(t *testing.T) {
	o, _, extra, _ := fixture(t)
	name, e := windows.UTF16PtrFromString(extra)
	if e != nil {
		t.Fatal(e)
	}
	h, e := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		t.Fatal(e)
	}
	r, e := o.Cleanup(t.Context())
	windows.CloseHandle(h)
	if e != nil || r.Removed != 0 || r.Reclaimable != 0 {
		t.Fatal(r, e)
	}
	deferred := false
	for _, f := range r.Files {
		if f.Name == filepath.Base(extra) && f.Busy && f.Action == "defer" {
			deferred = true
		}
	}
	if !deferred {
		t.Fatal("missing deferred copy")
	}
	r, e = o.Cleanup(t.Context())
	if e != nil || r.Removed != 7 {
		t.Fatal(r, e)
	}
	missing(t, extra)
}

func TestImportAuthenticatedLegacyCopy(t *testing.T) {
	o, _, extra, _ := fixture(t)
	exe := binary(o.Home)
	prev := change{exe, []byte("earlier"), []byte("active"), 0755}
	if e := o.backup([]change{prev}, []string{"codex"}); e != nil {
		t.Fatal(e)
	}
	current := change{exe, prev.after, []byte("new"), 0755}
	var m manifest
	o.remember(&m, "0.1.3", current)
	if len(m.Retired) != 2 || m.Retired[1].Digest != digest(prev.before) {
		t.Fatal(m.Retired)
	}
	items, e := o.History()
	if e != nil || len(items) != 1 {
		t.Fatal(e)
	}
	path := filepath.Join(o.archiveDir(), items[0].ID+".json")
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	b[len(b)-10] ^= 1
	if e = os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
	m = manifest{}
	o.remember(&m, "0.1.3", current)
	if len(m.Retired) != 1 {
		t.Fatal("tampered backup accepted")
	}
	if _, e = os.Stat(extra); e != nil {
		t.Fatal("legacy file removed during planning")
	}
}
