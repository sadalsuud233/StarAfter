package operator

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"starafter/internal/custody"
	"strings"
	"testing"
)

func TestTwoDisksAndDrill(t *testing.T) {
	old := inspect
	defer func() { inspect = old }()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(dir, "disk-a"), filepath.Join(dir, "disk-b")
	for _, p := range []string{a, b} {
		if e := os.Mkdir(p, 0700); e != nil {
			t.Fatal(e)
		}
	}
	inspect = func(p string) (custody.Device, error) { return custody.Device{Disk: p, Removable: true}, nil }
	const pass = "temporary-test-password-for-vault"
	var code string
	s := Session{Lang: "en", Dir: dir, Values: map[string]string{"dir": dir, "drive": a}}
	s.Prompt = func(kind, msg string) ([]byte, error) {
		switch kind {
		case "confirm":
			return []byte("YES"), nil
		case "dir":
			return []byte(b), nil
		case "card":
			code = strings.Split(msg, "\n")[3]
			return nil, nil
		case "secret":
			if strings.Contains(strings.ToLower(msg), "code") {
				return []byte(code), nil
			}
			return []byte(pass), nil
		}
		return nil, Cancel
	}
	_, e := s.Create("root", nil)
	if e != nil {
		t.Fatal(e)
	}
	paths, _ := filepath.Glob(filepath.Join(a, "*.vault"))
	if len(paths) != 1 {
		t.Fatal("missing primary")
	}
	path := paths[0]
	raw, _ := os.ReadFile(path)
	if bytes.Contains(raw, []byte(pass)) || bytes.Contains(raw, []byte(code)) {
		t.Fatal("plaintext")
	}
	s.Values["vault"] = path
	v, k, e := s.Unlock("root")
	if e != nil {
		t.Fatal(e)
	}
	defer clear(k)
	if s.Activate(v, k) == nil {
		t.Fatal("receipt omitted")
	}
	s.Values["receipt"] = filepath.Join(dir, ReceiptName(v))
	if e = s.Activate(v, k); e != nil {
		t.Fatal(e)
	}
	if _, e = v.Unlock("publisher", []byte(pass), false); e == nil {
		t.Fatal("root substitution")
	}
	if _, e = v.Unlock("root", []byte("not-the-password"), false); e == nil {
		t.Fatal("wrong password")
	}
	if _, e = s.Restore(); e != nil {
		t.Fatal(e)
	}
	inspect = func(string) (custody.Device, error) { return custody.Device{Disk: "same", Removable: true}, nil }
	if _, e = s.Restore(); e == nil {
		t.Fatal("same disk twice")
	}
	inspect = func(p string) (custody.Device, error) { return custody.Device{Disk: p, Removable: true}, nil }
	v.Password.Data[1] ^= 1
	if _, e = v.Unlock("root", []byte(pass), false); e == nil {
		t.Fatal("damaged vault")
	}
	alt, e := v.Unlock("root", []byte(code), true)
	if e != nil || !bytes.Equal(alt, k) {
		t.Fatal("independent recovery", e)
	}
	clear(alt)
	newV, e := custody.Protect(k, "root", []byte("new-password-test-only"), custody.Recovery())
	if e != nil || newV.Generation == v.Generation || s.Activate(newV, k) == nil {
		t.Fatal("old receipt reused")
	}
	if _, e = newV.Unlock("root", []byte(code), true); e == nil {
		t.Fatal("old recovery code")
	}
	if e = os.WriteFile(filepath.Join(b, filepath.Base(path)), []byte("corrupt"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Restore(); e == nil {
		t.Fatal("damaged backup")
	}
}
func TestConfirmationAndLock(t *testing.T) {
	a := App{Actions: []Action{{"danger", "操作", "operation", "", true, true}}}
	if _, e := a.Run("danger", nil, "en", nil); !errors.Is(e, Cancel) {
		t.Fatal(e)
	}
	count := 0
	s := Session{Guard: func() error {
		count++
		if count > 1 {
			return custody.Online
		}
		return nil
	}, Prompt: func(string, string) ([]byte, error) { return []byte("YES"), nil }}
	if !errors.Is(s.Confirm("test"), custody.Online) {
		t.Fatal("network change ignored")
	}
	s.Guard = nil
	s.Prompt = func(string, string) ([]byte, error) { return []byte("yes"), nil }
	if !errors.Is(s.Confirm("test"), Cancel) {
		t.Fatal("ambiguous input")
	}
}
func TestSyncStorage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("STARAFTER_SYNC_ROOT", dir)
	if custody.Safe(dir) == nil {
		t.Fatal("sync folder")
	}
	t.Setenv("STARAFTER_SYNC_ROOT", "")
	for _, f := range []string{"OneDrive - Work", "Dropbox", "iCloud Drive"} {
		p := filepath.Join(dir, f)
		os.Mkdir(p, 0700)
		if custody.Safe(p) == nil {
			t.Fatal(f)
		}
	}
}
