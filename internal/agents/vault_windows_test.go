package agents

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestEncryptedRestoreAndRollback(t *testing.T) {
	o := sandbox(t)
	path := filepath.Join(o.Home, "sample.json")
	put(t, o, "sample.json", "private-value")
	plan := []change{{path, []byte("private-value"), []byte("verified"), 0600}}
	if e := o.backup(plan, []string{"cursor"}); e != nil {
		t.Fatal(e)
	}
	items, e := o.History()
	if e != nil || len(items) != 1 {
		t.Fatal(e)
	}
	archive := filepath.Join(o.archiveDir(), items[0].ID+".json")
	b, e := os.ReadFile(archive)
	if e != nil || bytes.Contains(b, []byte("private-value")) || bytes.Contains(b, []byte("sample.json")) {
		t.Fatal("leak")
	}
	if e = o.ManageHistory(t.Context(), "restore", items[0].ID); e == nil {
		t.Fatal("unrelated edit accepted")
	}
	if e = applyAll(plan); e != nil {
		t.Fatal(e)
	}
	if e = o.ManageHistory(t.Context(), "restore", items[0].ID); e != nil || get(t, o, "sample.json") != "private-value" {
		t.Fatal("restore", e)
	}
	if e = applyAll(plan); e != nil {
		t.Fatal(e)
	}
	if e = o.validateChanges(plan); e == nil {
		t.Fatal("missing runtime")
	}
	if e = undoAll(plan, e); e == nil || get(t, o, "sample.json") != "private-value" {
		t.Fatal("rollback failed")
	}
}
