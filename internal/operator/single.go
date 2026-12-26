package operator

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"starafter/internal/custody"
	"starafter/internal/local"
	"strings"
	"time"
)

const singleUSB = "single-usb"

func (s *Session) storageError() error {
	switch s.V("storage") {
	case "", "dual":
		return nil
	case singleUSB:
		if s.File("local-backup") == "" {
			return nil
		}
	}
	return custody.Invalid
}

func (s *Session) singleConsent() (custody.Device, error) {
	if s.V("storage") != singleUSB {
		return custody.Device{}, custody.Invalid
	}
	dir := s.File("drive")
	d, err := inspect(dir)
	if err != nil || !d.Removable || d.Disk == "" {
		return custody.Device{}, custody.Storage
	}
	if s.ID == "init" {
		entries, e := os.ReadDir(dir)
		if e != nil {
			return custody.Device{}, e
		}
		for _, file := range entries {
			if strings.HasPrefix(file.Name(), "root-") && strings.HasSuffix(file.Name(), ".vault") {
				return custody.Device{}, errors.New("Root vault already present. Use drill or reset / 已有根密钥文件，请使用恢复演练或重建备份")
			}
		}
	}
	warning := s.Text("Only ONE encrypted USB copy. Loss or damage can permanently destroy the root key even with the recovery card. Confirm this is your encrypted, unsynchronized USB folder and accept that risk.", "只有一份加密 U 盘副本。损坏或丢失可能永久失去根密钥，恢复卡不能单独找回密钥。确认这里是已加密且未同步的 U 盘目录，并接受单盘风险。")
	if e := s.Confirm(warning + "\n" + dir); e != nil {
		return custody.Device{}, e
	}
	return d, nil
}

func (s *Session) verifySingleDevice(path string, expected custody.Device) error {
	if err := s.Check(); err != nil {
		return err
	}
	d, err := inspect(filepath.Dir(path))
	if err != nil || d != expected || !d.Removable || d.Disk == "" {
		return custody.Storage
	}
	return s.Check()
}

// Initialization deliberately does not issue a receipt. A separate recovery
// session must open the actual saved vault using both credentials.
func (s *Session) saveSingle(v custody.Vault, pass, code []byte, d custody.Device) error {
	path := filepath.Join(s.File("drive"), "root-"+v.Generation+".vault")
	if err := s.verifySingleDevice(path, d); err != nil {
		return err
	}
	if err := v.Save(path); err != nil {
		return err
	}
	if err := v.Drill(path, pass, code); err != nil {
		return err
	}
	return s.verifySingleDevice(path, d)
}

func (s *Session) drillSingle(v custody.Vault, k ed25519.PrivateKey, pass, code []byte, d custody.Device) error {
	path := s.File("vault")
	if filepath.Base(path) != "root-"+v.Generation+".vault" {
		return custody.Invalid
	}
	if err := s.verifySingleDevice(path, d); err != nil {
		return err
	}
	if err := v.Drill(path, pass, code); err != nil {
		return err
	}
	if err := s.verifySingleDevice(path, d); err != nil {
		return err
	}
	r := Receipt{Storage: singleUSB, Key: v.Header, Drives: []string{d.ID()}, Verified: time.Now().Unix()}
	r.Signature = ed25519.Sign(k, r.payload())
	if !r.Valid(v, k) || !r.VerifiedPublic() {
		return custody.Invalid
	}
	data, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	if e = local.Atomic(filepath.Join(s.File("dir"), ReceiptName(v)), data, 0600); e != nil {
		return e
	}
	return local.Atomic(filepath.Join(s.Dir, "last-drill.json"), data, 0600)
}
func (r Receipt) validDevices() bool {
	switch r.Storage {
	case "":
		return len(r.Drives) == 2 && r.Drives[0] != "" && r.Drives[1] != "" && r.Drives[0] != r.Drives[1]
	case singleUSB:
		return !r.Internal && len(r.Drives) == 1 && len(r.Drives[0]) == 64
	}
	return false
}

var singlePending = errors.New("Single USB recovery not verified. Run drill with --storage single-usb on the original drive / 单盘验证未通过，请用原 U 盘选择 single-usb 完成恢复演练")
