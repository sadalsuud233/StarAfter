package releaseops

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"starafter/internal/custody"
	"starafter/internal/operator"
	"starafter/internal/update"
)

const repo = "sadalsuud233/StarAfter"
const environment = "signed-release"
const base = "repos/" + repo

var protected = errors.New("Review login, admin rights, required reviewers, tag restrictions and Actions permissions / 请检查账号、管理员权限、审核人、环境标签限制及 Actions 权限")
var changed = errors.New("Plan, commit or signing policy changed. Prepare and approve again / 计划、源码或授权已变更，请重新预演和审批")
var remoteError = errors.New("GitHub CLI operation failed. Inspect the workflow before retrying / GitHub CLI 操作失败，请核对工作流再决定是否重试")

type Gate struct {
	Account, Repository                     string
	Admin, Reviewer, TagRestricted, Actions bool
	Snapshot                                string
}

func gh(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	c, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, "gh", args...)
	cmd.Env = append(os.Environ(), "GH_HOST=github.com", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	b, e := cmd.Output()
	if e != nil {
		return nil, remoteError
	}
	return b, nil
}
func api(ctx context.Context, path string, obj any) error {
	b, e := gh(ctx, nil, "api", "--hostname", "github.com", path)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, obj)
}
func gate(ctx context.Context) (Gate, error) {
	var user struct{ Login string }
	var r struct {
		Full        string `json:"full_name"`
		Permissions struct{ Admin bool }
	}
	var env struct {
		Rules []struct {
			Type      string
			Reviewers []json.RawMessage
		} `json:"protection_rules"`
		Branches struct {
			Custom bool `json:"custom_branch_policies"`
		} `json:"deployment_branch_policy"`
	}
	var actions struct{ Enabled bool }
	var g Gate
	if api(ctx, "user", &user) != nil || api(ctx, base, &r) != nil || r.Full != repo || user.Login == "" {
		return g, remoteError
	}
	g.Account = user.Login
	g.Repository = r.Full
	g.Admin = r.Permissions.Admin
	if api(ctx, base+"/actions/permissions", &actions) == nil {
		g.Actions = actions.Enabled
	}
	if api(ctx, base+"/environments/"+environment, &env) != nil {
		return g, protected
	}
	for _, rule := range env.Rules {
		if rule.Type == "required_reviewers" && len(rule.Reviewers) > 0 {
			g.Reviewer = true
		}
	}
	var branches struct {
		Policies []struct{ Name, Type string } `json:"branch_policies"`
	}
	if env.Branches.Custom && api(ctx, base+"/environments/"+environment+"/deployment-branch-policies", &branches) == nil && len(branches.Policies) > 0 {
		g.TagRestricted = true
		for _, p := range branches.Policies {
			if p.Type != "tag" || !strings.HasPrefix(p.Name, "v") {
				g.TagRestricted = false
			}
		}
	}
	b, _ := json.Marshal([]any{env, branches, r.Permissions, actions})
	g.Snapshot = update.Hash(b)
	if !g.Admin || !g.Reviewer || !g.TagRestricted || !g.Actions {
		return g, protected
	}
	return g, nil
}
func publicPolicy(ctx context.Context, tag string) (string, update.Trust, string, error) {
	var t update.Trust
	if !strings.HasPrefix(tag, "v") || !update.Stable(tag[1:]) {
		return "", t, "", changed
	}
	var sha struct{ SHA string }
	if api(ctx, base+"/commits/"+tag, &sha) != nil || !regexp.MustCompile("^[0-9a-f]{40}$").MatchString(sha.SHA) {
		return "", t, "", changed
	}
	read := func(path string) ([]byte, error) {
		var d struct{ Content string }
		if api(ctx, base+"/contents/"+path+"?ref="+sha.SHA, &d) != nil {
			return nil, remoteError
		}
		return base64.StdEncoding.DecodeString(d.Content)
	}
	root, err := read("internal/update/root.pub")
	if err != nil {
		return "", t, "", err
	}
	raw, err := read("internal/update/trust.json")
	if err != nil || json.Unmarshal(raw, &t) != nil || !t.Valid(string(root)) {
		return "", t, "", update.Invalid
	}
	var mainPolicy struct{ Content string }
	if api(ctx, base+"/contents/internal/update/trust.json?ref=main", &mainPolicy) != nil {
		return "", t, "", remoteError
	}
	active, e := base64.StdEncoding.DecodeString(mainPolicy.Content)
	var latest update.Trust
	if e != nil || json.Unmarshal(active, &latest) != nil || !latest.Valid(string(root)) || latest.Signature != t.Signature {
		return "", t, "", changed
	}
	return strings.TrimSpace(string(root)), t, sha.SHA, nil
}
func slot(s *operator.Session) (string, error) {
	switch s.V("standby") {
	case "A":
		return "STARAFTER_SIGNING_SEED", nil
	case "B":
		return "STARAFTER_SIGNING_SEED_B", nil
	}
	return "", changed
}
func manage(s *operator.Session) (string, error) {
	g, e := gate(s.Ctx)
	if s.ID == "status" {
		b, _ := json.MarshalIndent(g, "", "  ")
		if e != nil {
			return string(b), e
		}
		return string(b), nil
	}
	if e != nil {
		return "", e
	}
	root, t, commit, e := publicPolicy(s.Ctx, s.V("ref"))
	if e != nil {
		return "", e
	}
	trusted, e := loadRoot(s.File("root"))
	if e != nil || trusted != root {
		return "", update.Invalid
	}
	secret, e := slot(s)
	if e != nil {
		return "", e
	}
	title := fmt.Sprintf("@%s · %s / %s\n%s · %s\n%s\n%s", g.Account, repo, environment, s.V("ref"), commit, secret, t.Policy.Publisher)
	if s.ID == "upload" {
		v, key, e := s.Unlock("publisher")
		if e != nil {
			return "", e
		}
		defer clear(key)
		if v.Public != t.Policy.Publisher {
			return "", update.Invalid
		}
		if e = s.Confirm(title + "\n" + s.Text("Write the publisher seed to this secret and run the signing test?", "将发布密钥写入此 Secret 并运行签名测试？")); e != nil {
			return "", e
		}
		seed := key.Seed()
		defer clear(seed)
		b := make([]byte, base64.StdEncoding.EncodedLen(len(seed)))
		defer clear(b)
		base64.StdEncoding.Encode(b, seed)
		if again, err := gate(s.Ctx); err != nil || again != g {
			return "", changed
		}
		if _, e = gh(s.Ctx, b, "secret", "set", secret, "--env", environment, "--repo", "github.com/"+repo); e != nil {
			return "", e
		}
	} else if e = s.Confirm(title + "\n" + s.Text("Run the protected signing test?", "在受保护环境中执行签名测试？")); e != nil {
		return "", e
	}
	challenge := hex.EncodeToString(custody.Random(32))
	if e = dispatch(s.Ctx, "signing-probe.yml", s.V("ref"), map[string]string{"slot": s.V("standby"), "commit": commit, "nonce": challenge}); e != nil {
		return "", e
	}
	return s.Text("Probe submitted. Approve in GitHub, then run Check probe.", "已提交签名测试。请在 GitHub 审核，完成后运行“核验签名测试”。") + "\n" + challenge, nil
}
func dispatch(ctx context.Context, workflow, tag string, fields map[string]string) error {
	req, _ := json.Marshal(map[string]any{"ref": tag, "inputs": fields})
	_, e := gh(ctx, req, "api", "--hostname", "github.com", "--method", "POST", base+"/actions/workflows/"+workflow+"/dispatches", "--input", "-")
	return e
}
func checkProbe(s *operator.Session) (string, error) {
	root, t, commit, e := publicPolicy(s.Ctx, s.V("ref"))
	if e != nil {
		return "", e
	}
	trusted, e := loadRoot(s.File("root"))
	if e != nil || trusted != root {
		return "", update.Invalid
	}
	id := s.V("run")
	if !regexp.MustCompile("^[0-9]{1,24}$").MatchString(id) {
		return "", changed
	}
	var run struct {
		Conclusion, Path string
		SHA              string `json:"head_sha"`
		Title            string `json:"display_title"`
	}
	if api(s.Ctx, base+"/actions/runs/"+id, &run) != nil || run.Conclusion != "success" || run.Path != ".github/workflows/signing-probe.yml" || run.SHA != commit || run.Title != "Signing probe "+s.V("standby")+" "+s.V("nonce") {
		return "", changed
	}
	var jobs struct{ Jobs []struct{ Name string } }
	if api(s.Ctx, base+"/actions/runs/"+id+"/jobs", &jobs) != nil {
		return "", remoteError
	}
	for _, job := range jobs.Jobs {
		sig, ok := strings.CutPrefix(job.Name, "Proof ")
		if ok && update.CheckProbe(t.Policy.Publisher, s.V("nonce"), sig) {
			return s.Text("Verified publisher and challenge", "已验证发布公钥及挑战签名"), nil
		}
	}
	return "", update.Invalid
}
func manual(s *operator.Session) (string, error) {
	dir := s.File("dir")
	d, e := custody.Inspect(dir)
	if e != nil || !d.Removable {
		return "", custody.Storage
	}
	v, key, e := s.Unlock("publisher")
	if e != nil {
		return "", e
	}
	defer clear(key)
	name, e := slot(s)
	if e != nil {
		return "", e
	}
	p := filepath.Join(dir, "publisher-"+v.Generation+".seed")
	if e = s.Confirm(s.Text("Export a plaintext publisher secret to encrypted removable media only. Delete after import.", "仅在加密移动介质上导出明文发布密钥，手动导入后请移除。") + "\n" + name + "\n" + p); e != nil {
		return "", e
	}
	seed := key.Seed()
	defer clear(seed)
	b := make([]byte, base64.StdEncoding.EncodedLen(len(seed)))
	defer clear(b)
	base64.StdEncoding.Encode(b, seed)
	if e = custody.Exclusive(p, b); e != nil {
		return "", e
	}
	return name + " · " + environment, nil
}
