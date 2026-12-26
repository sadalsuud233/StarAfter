package operator

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"starafter/internal/custody"
	"starafter/internal/local"
)

func (s *Session) Unlock(role string) (custody.Vault, ed25519.PrivateKey, error) {
	path := s.File("vault")
	if e := custody.Safe(filepath.Dir(path)); e != nil {
		return custody.Vault{}, nil, e
	}
	if role == "root" {
		if err := s.storageError(); err != nil {
			return custody.Vault{}, nil, err
		}
		disk, e := inspect(filepath.Dir(path))
		if s.ID == "reset" && e == nil && !disk.Removable && s.File("local-backup") != "" {
			// A surviving internal copy may only rebuild the pair, never sign a release.
			disk, e = protectedDevice(filepath.Dir(path), false)
			if e != nil || disk.Removable || disk.Disk == "" {
				return custody.Vault{}, nil, custody.Storage
			}
			if e = s.Confirm(s.Text("Use this encrypted internal copy only to rebuild backups?", "仅使用内置盘副本重建两份备份？")); e != nil {
				return custody.Vault{}, nil, e
			}
		} else if e != nil || !disk.Removable || disk.Disk == "" {
			return custody.Vault{}, nil, custody.Storage
		}
	}
	v, e := custody.Read(path)
	if e != nil || v.Role != role {
		return v, nil, custody.Invalid
	}
	recover := s.V("unlock") == "recovery"
	label := s.Text("Master password", "主密码")
	if recover {
		label = s.Text("Recovery code", "恢复码")
	}
	b, e := s.Ask("secret", label)
	if e != nil {
		return v, nil, e
	}
	defer clear(b)
	key, e := v.Unlock(role, b, recover)
	if e != nil {
		return v, nil, e
	}
	return v, key, nil
}

func printCard(body string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		script := `$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Drawing
$printer=Get-CimInstance Win32_Printer | Where-Object {$_.Default -and $_.Local -and !$_.Shared -and $_.PortName -match '^USB[0-9]+$'}
if(@($printer).Count -ne 1){exit 1}
$text=[Console]::In.ReadToEnd()
$d=New-Object Drawing.Printing.PrintDocument
$d.PrinterSettings.PrinterName=$printer.Name
$d.DocumentName='Offline card'
$d.add_PrintPage({param($sender,$page); $font=New-Object Drawing.Font('Consolas',12);$page.Graphics.DrawString($text,$font,[Drawing.Brushes]::Black,50,80);$font.Dispose()})
$d.Print(); $d.Dispose()`
		cmd = exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", script)
	} else {
		data, e := exec.Command("/usr/bin/lpstat", "-v").Output()
		if e != nil {
			return custody.Storage
		}
		rows := strings.Split(strings.TrimSpace(string(data)), "\n")
		if len(rows) != 1 || !strings.Contains(rows[0], ": usb://") {
			return custody.Storage
		}
		name, _, _ := strings.Cut(rows[0], ":")
		parts := strings.Fields(name)
		if len(parts) == 0 {
			return custody.Storage
		}
		cmd = exec.Command("/usr/bin/lp", "-d", parts[len(parts)-1], "-t", "Offline card")
	}
	cmd.Stdin = strings.NewReader(body)
	return cmd.Run()
}

func (s *Session) credentials(role string, key ed25519.PrivateKey) (custody.Vault, []byte, []byte, error) {
	pass, e := s.Ask("secret", s.Text("New master password (14+ characters)", "新主密码（至少 14 个字符）"))
	if e != nil {
		return custody.Vault{}, nil, nil, e
	}
	fail := func(err error) (custody.Vault, []byte, []byte, error) {
		clear(pass)
		return custody.Vault{}, nil, nil, err
	}
	second, e := s.Ask("secret", s.Text("Repeat the password", "再次输入主密码"))
	defer clear(second)
	if e != nil || !bytes.Equal(pass, second) {
		return fail(custody.Invalid)
	}
	code := custody.Recovery()
	v, e := custody.Protect(key, role, pass, code)
	if e != nil {
		clear(code)
		return fail(e)
	}
	card := fmt.Sprintf("StarAfter  /  %s\nID  %s\n\n%s\n\nStore separately from all key files.", role, v.Generation, custody.Card(code))
	answer, e := s.Ask("card", card)
	if e == nil && string(answer) == "PRINT" {
		e = s.Confirm(s.Text("Print on the local USB printer? Printer queues can retain copies.", "在本机 USB 打印机打印？系统打印队列可能保留副本。"))
		if e == nil {
			e = printCard(card)
		}
	}
	if e != nil {
		clear(code)
		return fail(e)
	}
	check, e := s.Ask("secret", s.Text("Enter the recovery code from your card", "请根据恢复卡重新输入恢复码"))
	defer clear(check)
	actual := custody.Normalize(check)
	defer clear(actual)
	if e != nil || !bytes.Equal(actual, code) {
		clear(code)
		return fail(custody.Invalid)
	}
	return v, pass, code, nil
}

type Receipt struct {
	Key       custody.Header `json:"key"`
	Drives    []string       `json:"devices"`
	Verified  int64          `json:"verified"`
	Internal  bool           `json:"internal_backup,omitempty"`
	Storage   string         `json:"storage,omitempty"`
	Signature []byte         `json:"signature,omitempty"`
}

func (r Receipt) payload() []byte {
	r.Signature = nil
	b, _ := json.Marshal(r)
	return append([]byte("StarAfter/recovery/v1\n"), b...)
}
func (r Receipt) VerifiedPublic() bool {
	pub, e := base64.StdEncoding.DecodeString(r.Key.Public)
	return e == nil && len(pub) == ed25519.PublicKeySize && r.Key.Role == "root" && r.Verified > 0 && r.Verified <= time.Now().Unix()+60 && r.validDevices() && ed25519.Verify(pub, r.payload(), r.Signature)
}
func (r Receipt) Valid(v custody.Vault, k ed25519.PrivateKey) bool {
	return r.Key == v.Header && r.validDevices() && ed25519.Verify(k.Public().(ed25519.PublicKey), r.payload(), r.Signature)
}
func ReceiptName(v custody.Vault) string { return "verified-" + v.Generation + ".json" }
func (s *Session) Activate(v custody.Vault, k ed25519.PrivateKey) error {
	b, e := local.Read(s.File("receipt"))
	var r Receipt
	if e != nil || json.Unmarshal(b, &r) != nil || !r.Valid(v, k) {
		return errors.New("Complete the recovery drill first / 需要完成恢复验证")
	}
	if r.Storage == singleUSB {
		d, err := inspect(filepath.Dir(s.File("vault")))
		if err != nil || !d.Removable || d.ID() != r.Drives[0] {
			return singlePending
		}
	}
	if r.Internal {
		primary, err := protectedDevice(filepath.Dir(s.File("vault")), true)
		if err != nil {
			return err
		}
		if !primary.Removable || primary.ID() != r.Drives[0] {
			return custody.Storage
		}
	}
	return nil
}
func PublicDir(dir string) error {
	st, e := os.Stat(dir)
	if e != nil || !st.IsDir() {
		return custody.Storage
	}
	return nil
}
func (s *Session) Create(role string, key ed25519.PrivateKey) (string, error) {
	dir := s.File("dir")
	if e := custody.Safe(dir); e != nil {
		return "", e
	}
	var primary custody.Device
	single := role == "root" && s.V("storage") == singleUSB
	if role == "root" && s.storageError() != nil {
		return "", custody.Invalid
	}
	if single {
		var err error
		primary, err = s.singleConsent()
		if err != nil {
			return "", err
		}
	}
	if role == "root" && s.File("local-backup") != "" {
		if _, e := s.mixedPair(); e != nil {
			return "", e
		}
		if e := s.Confirm(s.Text("An encrypted root copy will remain on the internal disk after reconnecting. Confirm you accept this risk and the destination is outside sync folders.", "重新联网后内置盘仍会保留加密根密钥副本。确认接受该风险且目录未同步？") + "\n" + s.File("local-backup")); e != nil {
			return "", e
		}
	}
	if key == nil {
		_, k, e := ed25519.GenerateKey(nil)
		if e != nil {
			return "", e
		}
		key = k
		defer clear(key)
	}
	v, pass, code, e := s.credentials(role, key)
	if e != nil {
		return "", e
	}
	defer clear(pass)
	defer clear(code)
	name := role + "-" + v.Generation
	if single {
		if e = s.saveSingle(v, pass, code, primary); e != nil {
			return "", e
		}
	} else if role == "root" {
		if e = s.dual(v, key, pass, code, false); e != nil {
			return "", e
		}
	} else {
		path := filepath.Join(dir, name+".vault")
		if e = v.Save(path); e != nil {
			return "", e
		}
		if e = v.Drill(path, pass, code); e != nil {
			return "", e
		}
	}
	if e = custody.Exclusive(filepath.Join(dir, name+".pub"), []byte(v.Public+"\n")); e != nil {
		return "", e
	}
	if single {
		return s.Text("Single USB copy saved. Reopen the app and run drill --storage single-usb before signing.", "单盘副本已保存。请重新打开工具并选择 single-usb 进行独立恢复演练，完成前禁止签名。") + "\n" + name + "\n" + v.Public, nil
	}
	return s.Text("Verified. Keep the card separate. Replace every obsolete backup after a reset.", "恢复验证通过。请单独保存恢复卡。重置后请替换全部过期副本，旧凭据仍能解锁旧副本。") + "\n" + name + "\n" + v.Public, nil
}

var inspect = custody.Inspect

func (s *Session) dual(v custody.Vault, k ed25519.PrivateKey, pass, code []byte, drill bool) error {
	var drives []string
	fixed := s.File("local-backup")
	var pair devicePair
	if fixed != "" {
		var err error
		pair, err = s.mixedPair()
		if err != nil {
			return err
		}
	}
	dir := s.File("drive")
	name := "root-" + v.Generation + ".vault"
	for i := 0; i < 2; i++ {
		if i > 0 && fixed != "" {
			dir = fixed
		} else if i > 0 {
			b, e := s.Ask("dir", s.Text("Eject the first drive if needed. Select the second encrypted USB drive folder.", "可先安全弹出第一块盘。请选择第二块加密移动盘的目录。"))
			if e != nil {
				return e
			}
			dir = string(b)
		}
		if e := s.Check(); e != nil {
			return e
		}
		d, e := s.inspectCopy(dir, i)
		if e != nil {
			return e
		}
		if fixed != "" && d != pair[i] || d.Removable != (i == 0 || fixed == "") || d.Disk == "" || i > 0 && drives[0] == d.ID() {
			return custody.Storage
		}
		path := filepath.Join(dir, name)
		if !drill {
			if e = s.Confirm(fmt.Sprintf("%d/2  %s\n%s", i+1, path, s.Text("Confirm the drive is encrypted and not synced.", "请确认介质已加密且不在任何云同步范围内。"))); e != nil {
				return e
			}
			if now, err := s.inspectCopy(dir, i); err != nil || now != d {
				return custody.Storage
			}
			if e = v.Save(path); e != nil {
				return e
			}
		}
		if e = v.Drill(path, pass, code); e != nil {
			return e
		}
		if now, err := s.inspectCopy(dir, i); err != nil || now != d {
			return custody.Storage
		}
		drives = append(drives, d.ID())
	}
	if e := s.Check(); e != nil {
		return e
	}
	r := Receipt{Key: v.Header, Drives: drives, Verified: time.Now().Unix(), Internal: fixed != ""}
	r.Signature = ed25519.Sign(k, r.payload())
	b, _ := json.MarshalIndent(r, "", "  ")
	if e := local.Atomic(filepath.Join(s.File("dir"), ReceiptName(v)), b, 0600); e != nil {
		return e
	}
	return local.Atomic(filepath.Join(s.Dir, "last-drill.json"), b, 0600)
}
func (s *Session) Restore() (string, error) {
	if err := s.storageError(); err != nil {
		return "", err
	}
	path := s.File("vault")
	if filepath.Dir(path) != s.File("drive") {
		return "", custody.Storage
	}
	if s.File("local-backup") != "" {
		if _, e := s.mixedPair(); e != nil {
			return "", e
		}
	}
	disk, err := s.inspectCopy(filepath.Dir(path), 0)
	if err != nil || !disk.Removable || disk.Disk == "" {
		return "", custody.Storage
	}
	v, e := custody.Read(path)
	if e != nil || v.Role != "root" {
		return "", custody.Invalid
	}
	if e = custody.Safe(s.File("dir")); e != nil {
		return "", e
	}
	pass, e := s.Ask("secret", s.Text("Master password", "主密码"))
	if e != nil {
		return "", e
	}
	defer clear(pass)
	code, e := s.Ask("secret", s.Text("Recovery code", "恢复码"))
	if e != nil {
		return "", e
	}
	defer clear(code)
	k, e := v.Unlock("root", pass, false)
	if e != nil {
		return "", e
	}
	defer clear(k)
	if s.V("storage") == singleUSB {
		if e = s.drillSingle(v, k, pass, code, disk); e != nil {
			return "", e
		}
		return s.Text("Single USB recovery verified. No redundant copy.", "单盘恢复演练成功。仅有一份副本。"), nil
	}
	if e = s.dual(v, k, pass, code, true); e != nil {
		return "", e
	}
	return s.Text("Both copies recovered and verified.", "两份备份均已通过解锁与签名验证。"), nil
}
