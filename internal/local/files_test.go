package local

import (
	"context"
	"os"
	"path/filepath"
	"starafter/internal/testkit"
	"testing"
)

func TestLocalSettings(t *testing.T) {
	t.Setenv("STARAFTER_LANG", "zh-CN")
	if Language("") != "zh" || Language("en-US") != "en" {
		t.Fatal("language priority")
	}
	dir := testkit.Dir(t)
	t.Setenv("STARAFTER_STATE_DIR", dir)
	if StateDir("unused") != dir {
		t.Fatal("state override ignored")
	}
	path := filepath.Join(dir, "data")
	if b, err := Read(path); err != nil || b != nil {
		t.Fatal(err)
	}
	if err := Atomic(path, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Atomic(path, []byte("updated"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "updated" {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Locked(ctx, path+".lock", func() error { t.Fatal("ignored cancellation"); return nil }); err == nil {
		t.Fatal("expected failure")
	}
}
