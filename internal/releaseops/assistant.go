package releaseops

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"starafter/internal/custody"
	"starafter/internal/local"
	"starafter/internal/operator"
	"starafter/internal/update"
	"strings"
	"time"
)

const creds = "root ref standby"

func App() operator.App {
	return operator.App{Name: "StarAfter Release Assistant", Execute: run, Actions: []operator.Action{
		{ID: "preview", ZH: "本地发布预演", EN: "Preview release", Fields: "repo targets", High: false, Offline: false},
		{ID: "status", ZH: "GitHub 权限检查", EN: "Check GitHub", Fields: "", High: false, Offline: false},
		{ID: "publisher", ZH: "生成发布密钥", EN: "Create publisher", Fields: "dir", High: true, Offline: false},
		{ID: "manual", ZH: "手动配置导出", EN: "Manual export", Fields: "vault unlock standby dir", High: true, Offline: true},
		{ID: "upload", ZH: "上传与测试", EN: "Upload and probe", Fields: creds + " vault unlock", High: true, Offline: false},
		{ID: "probe", ZH: "签名测试", EN: "Run signing test", Fields: creds, High: true, Offline: false},
		{ID: "check-probe", ZH: "核验签名测试", EN: "Check probe", Fields: creds + " nonce run", High: false, Offline: false},
		{ID: "prepare", ZH: "准备审批计划", EN: "Prepare approval", Fields: "repo targets standby nonce run dir", High: true, Offline: false},
		{ID: "dispatch", ZH: "确认并触发发布", EN: "Approve release", Fields: "repo plan", High: true, Offline: false},
		{ID: "verify", ZH: "本地核验", EN: "Verify locally", Fields: "root policy version product platform file proof catalog", High: false, Offline: false},
		{ID: "archive", ZH: "验证重新签名", EN: "Verify re-signature", Fields: "root policy version file proof", High: false, Offline: false},
		{ID: "postcheck", ZH: "发布后复核", EN: "Check published assets", Fields: "root policy version product platform", High: false, Offline: false},
		{ID: "resign", ZH: "历史文件重新签名", EN: "Re-sign archive", Fields: "root policy catalog version file vault unlock dir", High: true, Offline: false},
	}}
}
func loadRoot(path string) (string, error) {
	b, e := local.Read(path)
	v := strings.TrimSpace(string(b))
	data, err := base64.StdEncoding.DecodeString(v)
	if e != nil || err != nil || len(data) != ed25519.PublicKeySize {
		return "", update.Invalid
	}
	return v, nil
}
func trust(root, path string) (update.Trust, error) {
	var t update.Trust
	b, e := local.Read(path)
	if e != nil || json.Unmarshal(b, &t) != nil || !t.Authentic(root) {
		return t, update.Invalid
	}
	return t, nil
}

var products = []string{"starafter", "key-manager", "release-assistant"}
var platforms = []string{"windows", "linux", "darwin"}

func targets(v string) ([]string, error) {
	var rows []string
	if v == "all" {
		for _, p := range products {
			for _, sys := range platforms {
				rows = append(rows, p+"/"+sys)
			}
		}
	} else {
		for _, raw := range strings.Split(v, ",") {
			pair := strings.TrimSpace(raw)
			p, system, _ := strings.Cut(pair, "/")
			if !slices.Contains(products, p) || !slices.Contains(platforms, system) || slices.Contains(rows, pair) {
				return nil, changed
			}
			rows = append(rows, pair)
		}
	}
	slices.Sort(rows)
	return rows, nil
}

type Plan struct {
	Tag, Commit, Tree, Policy, Publisher, Slot, TestRun, Challenge string
	Targets                                                        []string
	Dirty                                                          bool
	Changes, Risks                                                 []string
	Gate                                                           Gate
	Expires                                                        int64
}

func (p Plan) Digest() string { b, _ := json.Marshal(p); return update.Hash(b) }
func git(ctx context.Context, path string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", path, "--no-pager", "-c", "core.fsmonitor=false"}, args...)...)
	b, e := cmd.Output()
	return strings.TrimSpace(string(b)), e
}
func preview(ctx context.Context, dir, spec string) (Plan, error) {
	var p Plan
	list, e := targets(spec)
	if e != nil || dir == "" {
		return p, changed
	}
	p.Targets = list
	v, e := local.Read(filepath.Join(dir, "VERSION"))
	version := strings.TrimSpace(string(v))
	if e != nil || !update.Stable(version) {
		return p, changed
	}
	p.Tag = "v" + version
	if p.Commit, e = git(ctx, dir, "rev-parse", "HEAD"); e != nil {
		return p, e
	}
	if p.Tree, e = git(ctx, dir, "rev-parse", "HEAD^{tree}"); e != nil {
		return p, e
	}
	if !regexp.MustCompile("^[a-f0-9]{40}$").MatchString(p.Commit) {
		return p, changed
	}
	work, e := git(ctx, dir, "status", "--porcelain", "--untracked-files=all")
	if e != nil {
		return p, e
	}
	p.Dirty = work != ""
	if p.Dirty {
		p.Risks = append(p.Risks, "Uncommitted changes / 包含未提交变更")
	}
	baseTag, _ := git(ctx, dir, "describe", "--tags", "--abbrev=0", "--match", "v*", "--exclude", p.Tag)
	if baseTag == "" {
		baseTag = "HEAD"
	}
	diff, e := git(ctx, dir, "diff", "--name-only", baseTag, "--")
	if e != nil {
		return p, e
	}
	files := diff + "\n" + work
	for _, pair := range [][2]string{{"internal/agents", "Agent integrations / Agent 接入与修复"}, {"internal/bridge", "Prompt filtering / 意图过滤"}, {"internal/update", "Signature and upgrade policy / 签名及升级验证"}, {"keymanager", "Offline key management / 离线密钥管理"}, {"releaseops", "Publishing assistant / 发布助手"}, {".github/", "Workflow permissions / 工作流权限"}, {"docs/", "Documentation / 维护手册"}} {
		if strings.Contains(files, pair[0]) {
			p.Changes = append(p.Changes, pair[1])
		}
	}
	root, e := loadRoot(filepath.Join(dir, "internal/update/root.pub"))
	t, err := trust(root, filepath.Join(dir, "internal/update/trust.json"))
	if e != nil || err != nil || !t.Valid(root) {
		p.Risks = append(p.Risks, "No active release authority / 尚无有效发布授权")
	} else {
		p.Policy = update.Hash([]byte(t.Signature))
		p.Publisher = t.Policy.Publisher
	}
	return p, nil
}
func (p Plan) Report() string {
	b, _ := json.MarshalIndent(p, "", "  ")
	return "Release review · 发布预览\n" + string(b) + "\nSHA-256  " + p.Digest()
}
func (s Plan) check(ctx context.Context, dir string) error {
	p, e := preview(ctx, dir, strings.Join(s.Targets, ","))
	if e != nil || p.Dirty || len(p.Risks) > 0 || s.Expires <= time.Now().Unix() || s.Expires > time.Now().Add(24*time.Hour+time.Minute).Unix() {
		return changed
	}
	root, e := loadRoot(filepath.Join(dir, "internal/update/root.pub"))
	if e != nil {
		return e
	}
	remote, t, commit, e := publicPolicy(ctx, p.Tag)
	if e != nil || root != remote || commit != p.Commit || update.Hash([]byte(t.Signature)) != p.Policy {
		return changed
	}
	p.Gate, e = gate(ctx)
	if e != nil {
		return e
	}
	p.Slot, p.Expires, p.TestRun, p.Challenge = s.Slot, s.Expires, s.TestRun, s.Challenge
	if p.Digest() != s.Digest() {
		return changed
	}
	test := &operator.Session{Ctx: ctx, Values: map[string]string{"root": filepath.Join(dir, "internal/update/root.pub"), "standby": s.Slot, "ref": s.Tag, "run": s.TestRun, "nonce": s.Challenge}}
	_, e = checkProbe(test)
	return e
}
func approval(s *operator.Session) (string, error) {
	var p Plan
	dir := s.File("repo")
	if s.ID == "dispatch" {
		b, e := local.Read(s.File("plan"))
		if e != nil || json.Unmarshal(b, &p) != nil {
			return "", changed
		}
		if e = p.check(s.Ctx, dir); e != nil {
			return "", e
		}
		if e = s.Confirm(p.Report() + "\n" + s.Text("Start production release of ONLY these targets?", "确认触发以上目标的正式发布？")); e != nil {
			return "", e
		}
		if e = p.check(s.Ctx, dir); e != nil {
			return "", e
		}
		receipt := filepath.Join(s.Dir, "submitted-"+p.Digest()+".json")
		if e = custody.Exclusive(receipt, b); e != nil {
			return "", changed
		}
		payload, err := json.Marshal(p)
		if err != nil {
			return "", err
		}
		e = dispatch(s.Ctx, "release.yml", p.Tag, map[string]string{"approval": base64.StdEncoding.EncodeToString(payload), "slot": p.Slot, "commit": p.Commit, "policy": p.Policy, "targets": strings.Join(p.Targets, ","), "plan": p.Digest(), "expires": fmt.Sprint(p.Expires)})
		if e != nil {
			return "", e
		}
		return s.Text("Submitted. Monitor protected jobs in Actions.", "已提交，请在 Actions 中核对受保护的任务。"), nil
	}
	p, e := preview(s.Ctx, dir, s.V("targets"))
	if e != nil {
		return "", e
	}
	if s.ID == "preview" {
		if s.Machine {
			data, err := json.Marshal(map[string]any{"plan": p, "digest": p.Digest(), "ready": false, "stage": "preview"})
			return string(data), err
		}
		return p.Report(), nil
	}
	if p.Dirty || len(p.Risks) > 0 {
		return "", changed
	}
	p.Expires = time.Now().Add(24 * time.Hour).Unix()
	p.Gate, e = gate(s.Ctx)
	if e != nil {
		return "", e
	}
	p.Slot = s.V("standby")
	p.TestRun = s.V("run")
	p.Challenge = s.V("nonce")
	if e = p.check(s.Ctx, dir); e != nil {
		return "", e
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	if operator.PublicDir(s.File("dir")) != nil {
		return "", custody.Storage
	}
	path := filepath.Join(s.File("dir"), "approval-"+p.Digest()[:12]+".json")
	return p.Report() + "\n" + path, custody.Exclusive(path, b)
}
func run(s *operator.Session) (string, error) {
	switch s.ID {
	case "preview", "prepare", "dispatch":
		return approval(s)
	case "publisher":
		return s.Create("publisher", nil)
	case "manual":
		return manual(s)
	case "upload", "status", "probe":
		return manage(s)
	case "check-probe":
		return checkProbe(s)
	}
	root, e := loadRoot(s.File("root"))
	if e != nil {
		return "", e
	}
	t, e := trust(root, s.File("policy"))
	if e != nil {
		return "", e
	}
	v := s.V("version")
	if !update.Stable(v) {
		return "", update.Invalid
	}
	if s.ID == "archive" {
		raw, e := local.Read(s.File("file"))
		if e != nil || raw == nil {
			return "", update.Invalid
		}
		side, e := local.Read(s.File("proof"))
		var sig update.Signed
		if e != nil || json.Unmarshal(side, &sig) != nil || sig.VerifyWithRoot(root, t, v, "archive") != nil || sig.Manifest.SHA256[filepath.Base(s.File("file"))] != update.Hash(raw) {
			return "", update.Invalid
		}
		return s.Text("Verified re-signed archive", "重新签名及审核记录验证通过"), nil
	}
	if s.ID == "resign" {
		return resign(s, root, t, v)
	}
	prod, platform := s.V("product"), s.V("platform")
	if !slices.Contains(products, prod) || !slices.Contains(platforms, platform) {
		return "", changed
	}
	var data, proof []byte
	if s.ID == "postcheck" {
		name := update.ProductBundle(prod, v, platform)
		get := func(n string) ([]byte, error) {
			return gh(s.Ctx, nil, "release", "download", "v"+v, "--repo", "github.com/"+repo, "-p", n, "-O", "-")
		}
		if proof, e = get(name + ".sig.json"); e != nil {
			return "", e
		}
		if data, e = get(name); e != nil {
			return "", e
		}
	} else {
		if data, e = local.Read(s.File("file")); e != nil {
			return "", e
		}
		if proof, e = local.Read(s.File("proof")); e != nil {
			return "", e
		}
	}
	var cat *update.Catalog
	if path := s.File("catalog"); path != "" {
		b, err := local.Read(path)
		if err != nil || json.Unmarshal(b, &cat) != nil || cat == nil {
			return "", update.Invalid
		}
	}
	if e = update.VerifyArchiveWithCatalog(root, t, v, prod, platform, data, proof, cat); e != nil {
		return "", e
	}
	return s.Text("Both signatures and member hashes passed.", "内外签名和全部文件摘要核验通过。") + "\n" + update.Hash(data), nil
}
func resign(s *operator.Session, root string, t update.Trust, v string) (string, error) {
	data, e := local.Read(s.File("file"))
	if e != nil || len(data) == 0 || !t.Valid(root) {
		return "", update.Invalid
	}
	b, e := local.Read(s.File("catalog"))
	var c update.Catalog
	entry := update.Entry{Version: v, Target: filepath.Base(s.File("file")), SHA256: update.Hash(data)}
	if e != nil || json.Unmarshal(b, &c) != nil || !c.Covers(root, entry, t) {
		return "", update.Invalid
	}
	if strings.TrimSpace(update.Root) != root {
		return "", update.Invalid
	}
	vault, key, e := s.Unlock("publisher")
	if e != nil {
		return "", e
	}
	defer clear(key)
	if vault.Public != t.Policy.Publisher {
		return "", update.Invalid
	}
	if e = s.Confirm(s.Text("Sign this reviewed archive?", "重新签署这一已审核文件？") + "\n" + entry.Target + "\n" + entry.SHA256); e != nil {
		return "", e
	}
	sig, e := update.Sign(key, t, update.Manifest{Version: v, System: "archive", Epoch: t.Policy.Epoch, SHA256: map[string]string{entry.Target: entry.SHA256}})
	if e != nil {
		return "", e
	}
	if e = operator.PublicDir(s.File("dir")); e != nil {
		return "", e
	}
	sig.History = &c
	out, _ := json.MarshalIndent(sig, "", "  ")
	path := filepath.Join(s.File("dir"), entry.Target+".archive.sig.json")
	return path, custody.Exclusive(path, out)
}
