// Package keymanager is the offline operator. No publishing commands are linked.
package keymanager

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"starafter/internal/custody"
	"starafter/internal/local"
	"starafter/internal/operator"
	"starafter/internal/update"
)

const authFields = "mode vault unlock receipt policy"

func App() operator.App {
	return operator.App{Name: "StarAfter Key Manager", Execute: run, Actions: []operator.Action{
		{ID: "health", ZH: "密钥健康", EN: "Key health", Fields: "root policy", High: false, Offline: false},
		{ID: "offline", ZH: "离线环境检查", EN: "Check isolation", Fields: "mode", High: false, Offline: false},
		{ID: "devices", ZH: "检测备份介质", EN: "Inspect drive", Fields: "drive", High: false, Offline: false},
		{ID: "pair", ZH: "检查移动盘与内置盘", EN: "Check USB + internal", Fields: "drive local-backup"},
		{ID: "init", ZH: "生成离线根密钥", EN: "Create offline root", Fields: "mode storage drive local-backup dir", High: true, Offline: true},
		{ID: "drill", ZH: "恢复演练", EN: "Recovery drill", Fields: "mode storage vault drive local-backup dir", High: true, Offline: true},
		{ID: "reset", ZH: "重置与重建备份", EN: "Reset and rebuild", Fields: "mode storage vault unlock drive local-backup dir", High: true, Offline: true},
		{ID: "authorize", ZH: "授权、续期与轮换", EN: "Authorize / rotate", Fields: authFields + " pub days ca dir", High: true, Offline: true},
		{ID: "revoke", ZH: "紧急吊销", EN: "Revoke", Fields: authFields + " block dir", High: true, Offline: true},
		{ID: "endorse", ZH: "签署审核清单", EN: "Sign review", Fields: authFields + " review dir", High: true, Offline: true},
		{ID: "verify", ZH: "核对历史文件", EN: "Check archive", Fields: "root policy catalog version file", High: false, Offline: false},
		{ID: "policies", ZH: "授权记录", EN: "Policy history", Fields: "", High: false, Offline: false},
	}}
}
func readPub(path string) (string, error) {
	b, e := local.Read(path)
	if e != nil {
		return "", e
	}
	p := strings.TrimSpace(string(b))
	raw, e := base64.StdEncoding.DecodeString(p)
	if e != nil || len(raw) != ed25519.PublicKeySize || base64.StdEncoding.EncodeToString(raw) != p {
		return "", update.Invalid
	}
	return p, nil
}
func readPolicy(root, path string) (update.Trust, error) {
	var t update.Trust
	b, e := local.Read(path)
	if e != nil || json.Unmarshal(b, &t) != nil || !t.Authentic(root) {
		return t, update.Invalid
	}
	return t, nil
}
func Alert(t update.Trust, now time.Time) int {
	remaining := t.Policy.Until - now.Unix()
	if remaining <= 0 {
		return -1
	}
	for _, n := range []int{1, 7, 14, 30} {
		if remaining <= int64(n)*86400 {
			return n
		}
	}
	return 0
}
func health(s *operator.Session) (string, error) {
	report := custody.InspectIsolation(s.Lang)
	detail := report.Summary
	if !report.Ready {
		detail += "\n" + s.Text("Open Check isolation to see live details.", "请打开「离线环境检查」查看实时原因。")
	}
	var r operator.Receipt
	b, _ := local.Read(filepath.Join(s.Dir, "last-drill.json"))
	drill := s.Text("Recovery drill due", "需要恢复演练")
	if json.Unmarshal(b, &r) == nil && r.VerifiedPublic() && r.Verified > time.Now().AddDate(0, 0, -90).Unix() {
		drill = s.Text("Last drill ", "上次演练 ") + time.Unix(r.Verified, 0).Format("2006-01-02")
	}
	info := detail + "\n" + drill
	if r.VerifiedPublic() && r.Storage == "single-usb" {
		info += "\n" + s.Text("Single USB only. No redundant copy.", "单 U 盘模式，只有一份副本。")
	}
	path := s.File("policy")
	var root string
	var e error
	if path == "" {
		if !r.VerifiedPublic() {
			return info, nil
		}
		root = r.Key.Public
		prefix := "policy-" + update.Hash([]byte(root))[:16] + "-"
		files, _ := os.ReadDir(s.Dir)
		for _, f := range files {
			if strings.HasPrefix(f.Name(), prefix) && strings.HasSuffix(f.Name(), ".json") {
				path = filepath.Join(s.Dir, f.Name())
			}
		}
		if path == "" {
			return info + "\n" + s.Text("No local authorization found", "尚无本地授权记录"), nil
		}
	} else {
		root, e = readPub(s.File("root"))
		if e != nil {
			return "", e
		}
	}
	t, e := readPolicy(root, path)
	if e != nil {
		return "", e
	}
	n := Alert(t, time.Now())
	status := s.Text("Active", "有效")
	if !t.Valid(root) {
		status = s.Text("Inactive or revoked. Stop signing and review policy.", "授权已失效或已吊销，请停止签名并核对策略。")
	} else if n > 0 {
		status = fmt.Sprintf(s.Text("Renew within %d days", "请在 %d 天内完成续期或轮换"), n)
	}
	return fmt.Sprintf("%s\n%s\n%s  %d\n%s\n%s %d / %d", info, status, s.Text("Epoch", "授权序号"), t.Policy.Epoch, time.Unix(t.Policy.Until, 0).Format(time.RFC3339), s.Text("Revoked keys / denied artifacts", "吊销密钥 / 拦截项目"), len(t.Policy.Revoked), len(t.Policy.Denied)), nil
}
func run(s *operator.Session) (string, error) {
	switch s.ID {
	case "health":
		return health(s)
	case "offline":
		r := custody.InspectIsolation(s.Lang)
		if s.Machine {
			b, e := json.Marshal(r)
			if e != nil {
				return "", e
			}
			return string(b), r.Err()
		}
		if !r.Ready {
			return "", r.Err()
		}
		return r.String(), nil
	case "devices":
		d, e := inspectDrive(s.File("drive"))
		if e != nil {
			return "", e
		}
		return fmt.Sprintf(s.Text("Device %s · removable %t", "设备 %s · 可移动 %t"), d.ID()[:12], d.Removable), nil
	case "pair":
		return s.CheckPair()
	case "init":
		return s.Create("root", nil)
	case "drill":
		return s.Restore()
	case "reset":
		_, k, e := s.Unlock("root")
		if e != nil {
			return "", e
		}
		defer clear(k)
		if e = s.Confirm(s.Text("Rebuild backups and replace the recovery code? Old copies remain valid.", "按所选模式重建备份并更新恢复码？旧副本仍可用原凭据解锁。")); e != nil {
			return "", e
		}
		return s.Create("root", k)
	case "policies":
		entries, e := os.ReadDir(s.Dir)
		if os.IsNotExist(e) {
			return "[]", nil
		}
		if e != nil {
			return "", e
		}
		var rows []string
		for _, f := range entries {
			if strings.HasPrefix(f.Name(), "policy-") {
				rows = append(rows, f.Name())
			}
		}
		return strings.Join(rows, "\n"), nil
	case "verify":
		root, e := readPub(s.File("root"))
		if e != nil {
			return "", e
		}
		t, e := readPolicy(root, s.File("policy"))
		if e != nil {
			return "", e
		}
		var c update.Catalog
		b, e := local.Read(s.File("catalog"))
		if e != nil || json.Unmarshal(b, &c) != nil {
			return "", update.Invalid
		}
		data, e := local.Read(s.File("file"))
		if e != nil || data == nil {
			return "", update.Invalid
		}
		entry := update.Entry{Version: s.V("version"), Target: filepath.Base(s.File("file")), SHA256: update.Hash(data)}
		if !c.Covers(root, entry, t) {
			return "", update.Invalid
		}
		return s.Text("Reviewed historical asset", "历史文件核验通过"), nil
	}
	if e := operator.PublicDir(s.File("dir")); e != nil {
		return "", e
	}
	v, k, e := s.Unlock("root")
	if e != nil {
		return "", e
	}
	defer clear(k)
	if e = s.Activate(v, k); e != nil {
		return "", e
	}
	root := v.Public
	prev, err := readPolicy(root, s.File("policy"))
	if err != nil && (s.File("policy") != "" || s.ID != "authorize") {
		return "", err
	}
	prefix := "policy-" + update.Hash([]byte(root))[:16] + "-"
	entries, e := os.ReadDir(s.Dir)
	if e != nil {
		return "", e
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), prefix) {
			known, e := readPolicy(root, filepath.Join(s.Dir, entry.Name()))
			if e != nil || known.Policy.Epoch > prev.Policy.Epoch || known.Policy.Epoch == prev.Policy.Epoch && known.Signature != prev.Signature {
				return "", errors.New("Supply the latest signed policy / 请提供最新授权策略")
			}
		}
	}
	if s.ID == "endorse" {
		b, e := local.Read(s.File("review"))
		if e != nil {
			return "", e
		}
		var req update.Request
		if json.Unmarshal(b, &req) != nil || req.Check(root, prev) != nil {
			return "", update.Invalid
		}
		r := req.Review
		preview, _ := json.MarshalIndent(req, "", "  ")
		if e = s.Confirm(s.Text("Confirm independent review of ALL listed files and hashes", "确认已独立审核以下每个文件及其摘要") + "\n" + string(preview)); e != nil {
			return "", e
		}
		c, e := update.Endorse(k, r)
		if e != nil {
			return "", e
		}
		data, _ := json.MarshalIndent(c, "", "  ")
		return save(s, "catalog-"+update.Hash(data)[:16]+".json", data)
	}
	p, e := policy(s, prev, root)
	if e != nil {
		return "", e
	}
	display, _ := json.MarshalIndent(p, "", "  ")
	if e = s.Confirm(s.Text("Sign this public policy?", "确认签署以下公开策略？") + "\n" + string(display)); e != nil {
		return "", e
	}
	t := update.Authorize(k, p)
	if !t.Authentic(root) || s.ID == "authorize" && !t.Valid(root) {
		return "", update.Invalid
	}
	data, _ := json.MarshalIndent(t, "", "  ")
	name := fmt.Sprintf("%s%08d.json", prefix, p.Epoch)
	if e = custody.Exclusive(filepath.Join(s.Dir, name), data); e != nil {
		return "", e
	}
	return save(s, name, data)
}

var inspectDrive = custody.Inspect

func save(s *operator.Session, name string, b []byte) (string, error) {
	if e := s.Check(); e != nil {
		return "", e
	}
	path := filepath.Join(s.File("dir"), name)
	return path, custody.Exclusive(path, b)
}

func policy(s *operator.Session, prev update.Trust, root string) (update.Policy, error) {
	p := prev.Policy
	p.Epoch++
	if s.ID == "revoke" {
		v := s.V("block")
		if strings.HasPrefix(v, "v") && update.Stable(v[1:]) {
			p.Denied = append(p.Denied, v)
		} else if h, e := hex.DecodeString(v); e == nil && len(h) == 32 {
			p.Denied = append(p.Denied, strings.ToLower(v))
		} else if b, e := base64.StdEncoding.DecodeString(v); e == nil && len(b) == 32 && v == base64.StdEncoding.EncodeToString(b) && v != root {
			p.Revoked = append(p.Revoked, v)
		} else {
			return p, update.Invalid
		}
		return p, nil
	}
	pub, e := readPub(s.File("pub"))
	if e != nil || pub == root || slices.Contains(p.Revoked, pub) {
		return p, update.Invalid
	}
	days, e := strconv.Atoi(s.V("days"))
	if e != nil || days < 1 || days > 730 {
		return p, update.Invalid
	}
	now := time.Now()
	p.From = now.Unix()
	p.Publisher = pub
	p.Until = now.AddDate(0, 0, days).Unix()
	if path := s.File("ca"); path != "" {
		data, e := local.Read(path)
		if e != nil {
			return p, e
		}
		p.TSA = nil
		for len(strings.TrimSpace(string(data))) > 0 {
			block, next := pem.Decode(data)
			if block == nil || block.Type != "CERTIFICATE" {
				return p, update.Invalid
			}
			c, err := x509.ParseCertificate(block.Bytes)
			if err != nil || !c.IsCA {
				return p, update.Invalid
			}
			p.TSA = append(p.TSA, base64.StdEncoding.EncodeToString(block.Bytes))
			data = next
		}
		if len(p.TSA) == 0 {
			return p, update.Invalid
		}
	}
	return p, nil
}
