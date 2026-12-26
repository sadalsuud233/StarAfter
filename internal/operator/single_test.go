package operator

import (
	"encoding/json"
	"os"
	"path/filepath"
	"starafter/internal/custody"
	"strings"
	"testing"
)

func TestSingleUSBRecovery(t *testing.T) {
	old := inspect
	defer func() { inspect = old }()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Exercise only the simulated device provider. No user folders or real keys.
	disk := filepath.Join(base, "usb")
	if err = os.Mkdir(disk, 0700); err != nil {
		t.Fatal(err)
	}
	d := custody.Device{Disk: "simulation-id", Removable: true}
	inspect = func(string) (custody.Device, error) { return d, nil }
	s := Session{Lang: "en", ID: "init", Dir: base, Values: map[string]string{"dir": base, "drive": disk, "storage": "single-usb"}}
	const pass = "test-only long local password"
	var code string
	calls := 0
	agree := false
	s.Prompt = func(kind, text string) ([]byte, error) {
		if kind == "confirm" && agree {
			return []byte("YES"), nil
		}
		if kind == "secret" {
			calls++
			if strings.Contains(strings.ToLower(text), "code") {
				return []byte(code), nil
			}
			return []byte(pass), nil
		}
		if kind == "card" {
			code = strings.Split(text, "\n")[3]
			return nil, nil
		}
		return nil, Cancel
	}
	if _, err := s.Create("root", nil); err == nil || calls != 0 {
		t.Fatal("no explicit risk acceptance")
	}
	agree = true
	d.Removable = false
	if _, err := s.Create("root", nil); err == nil || calls != 0 {
		t.Fatal("fixed device accepted")
	}
	d.Removable = true
	if _, err := s.Create("root", nil); err != nil {
		t.Fatal(err)
	}
	paths, _ := filepath.Glob(filepath.Join(disk, "*.vault"))
	if len(paths) != 1 {
		t.Fatal("unexpected number of vaults")
	}
	if _, err := s.Create("root", nil); err == nil {
		t.Fatal("duplicate init")
	}
	s.Values["local-backup"] = base
	if _, err := s.Create("root", nil); err == nil {
		t.Fatal("mixed modes accepted")
	}
	delete(s.Values, "local-backup")
	s.Values["vault"] = paths[0]
	v, k, e := s.Unlock("root")
	if e != nil {
		t.Fatal(e)
	}
	defer clear(k)
	s.Values["receipt"] = filepath.Join(base, ReceiptName(v))
	if _, err := os.Stat(s.File("receipt")); !os.IsNotExist(err) {
		t.Fatal("receipt before independent drill")
	}
	if s.Activate(v, k) == nil {
		t.Fatal("activated before drill")
	}
	s.ID = "drill"
	original := code
	code = strings.Repeat("X", 32)
	if _, err := s.Restore(); err == nil || s.Activate(v, k) == nil {
		t.Fatal("invalid recovery code")
	}
	code = original
	if _, err := s.Restore(); err != nil {
		t.Fatal(err)
	}
	if err := s.Activate(v, k); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(s.File("receipt"))
	if err != nil {
		t.Fatal(err)
	}
	var receipt Receipt
	if json.Unmarshal(data, &receipt) != nil || receipt.Storage != "single-usb" || len(receipt.Drives) != 1 || !receipt.VerifiedPublic() {
		t.Fatal("wrong single receipt")
	}
	receipt.Storage = ""
	if receipt.Valid(v, k) || receipt.VerifiedPublic() {
		t.Fatal("single USB impersonated dual")
	}
	d.Disk = "other"
	if s.Activate(v, k) == nil {
		t.Fatal("device changed")
	}
}
