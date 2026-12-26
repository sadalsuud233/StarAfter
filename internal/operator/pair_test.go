package operator

import (
	"os"
	"path/filepath"
	"starafter/internal/custody"
	"strings"
	"testing"
)

func TestMixedDrives(t *testing.T) {
	old, oldInspect := protectedDevice, inspect
	defer func() { protectedDevice, inspect = old, oldInspect }()
	base, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	a, b := filepath.Join(base, "usb"), filepath.Join(base, "local")
	for _, d := range []string{a, b} {
		if e = os.Mkdir(d, 0700); e != nil {
			t.Fatal(e)
		}
	}
	s := Session{Lang: "en", Dir: base, ID: "init", Values: map[string]string{"dir": base, "drive": a, "local-backup": b}}
	const password = "temporary-test-password-013"
	var code string
	interactions := 0
	s.Prompt = func(k, q string) ([]byte, error) {
		interactions++
		switch k {
		case "confirm":
			return []byte("YES"), nil
		case "card":
			code = strings.Split(q, "\n")[3]
			return nil, nil
		case "secret":
			if strings.Contains(strings.ToLower(q), "code") {
				return []byte(code), nil
			}
			return []byte(password), nil
		}
		return nil, Cancel
	}
	protectedDevice = func(dir string, usb bool) (custody.Device, error) {
		return custody.Device{Disk: "same", Removable: usb}, nil
	}
	if _, e = s.Create("root", nil); e == nil || interactions != 0 {
		t.Fatal("same physical disk")
	}
	protectedDevice = func(dir string, usb bool) (custody.Device, error) {
		return custody.Device{}, custody.ErrProtectionUnknown
	}
	if _, e = s.Create("root", nil); e == nil || interactions != 0 {
		t.Fatal("asked for credentials before checking protection")
	}
	inspect = func(dir string) (custody.Device, error) { return custody.Device{Disk: dir, Removable: dir == a}, nil }
	protectedDevice = func(dir string, usb bool) (custody.Device, error) { return inspect(dir) }
	if _, e = s.CheckPair(); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Create("root", nil); e != nil {
		t.Fatal(e)
	}
	files, _ := filepath.Glob(filepath.Join(a, "*.vault"))
	if len(files) != 1 {
		t.Fatal("primary missing")
	}
	s.Values["vault"] = files[0]
	v, k, e := s.Unlock("root")
	if e != nil {
		t.Fatal(e)
	}
	defer clear(k)
	s.Values["receipt"] = filepath.Join(base, ReceiptName(v))
	if e = s.Activate(v, k); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Restore(); e != nil {
		t.Fatal(e)
	}
	s.Values["vault"] = filepath.Join(b, filepath.Base(files[0]))
	s.ID = "authorize"
	if _, _, e = s.Unlock("root"); e == nil {
		t.Fatal("signed from fixed disk")
	}
	s.ID = "reset"
	if _, backup, err := s.Unlock("root"); err != nil {
		t.Fatal(err)
	} else {
		clear(backup)
	}
	protectedDevice = func(dir string, usb bool) (custody.Device, error) {
		return custody.Device{Disk: "replaced", Removable: true}, nil
	}
	if s.Activate(v, k) == nil {
		t.Fatal("wrong USB accepted")
	}
}
