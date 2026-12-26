package update

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"starafter/internal/local"
)

const repository = "sadalsuud233/StarAfter"
const limit = 96 << 20

func allowed(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Fragment != "" {
		return false
	}
	switch u.Host {
	case "api.github.com":
		return u.Path == "/repos/"+repository+"/releases/latest"
	case "raw.githubusercontent.com":
		return u.Path == "/"+repository+"/main/internal/update/trust.json"
	case "github.com":
		return strings.HasPrefix(u.Path, "/"+repository+"/releases/download/") && !strings.Contains(u.Path, "..")
	case "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return true
	}
	return false
}
func bounded(r io.Reader, n int64) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(r, n+1))
	if e != nil || int64(len(b)) > n {
		return nil, Invalid
	}
	return b, nil
}
func fetch(ctx context.Context, address string, n int64) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil || !allowed(req.URL) {
		return nil, Invalid
	}
	c := http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || !allowed(r.URL) {
			return Invalid
		}
		return nil
	}}
	res, e := c.Do(req)
	if e != nil {
		return nil, errors.New("GitHub connection failed / GitHub 连接失败")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub HTTP %d", res.StatusCode)
	}
	return bounded(res.Body, n)
}
func unpack(raw []byte, floor Trust, version, system, arch string) ([]byte, Signed, error) {
	var sig Signed
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil || len(z.File) > 2048 {
		return nil, sig, Invalid
	}
	asset := Asset(system, arch)
	var exe []byte
	hashes := map[string]string{}
	remain := int64(limit)
	seenProof := false
	for _, f := range z.File {
		name, ok := strings.CutPrefix(f.Name, "StarAfter/")
		if !ok || !filepath.IsLocal(name) || strings.Contains(name, `\`) || filepath.ToSlash(filepath.Clean(name)) != name || !f.Mode().IsRegular() {
			return nil, sig, Invalid
		}
		if f.UncompressedSize64 > uint64(remain) {
			return nil, sig, Invalid
		}
		stream, e := f.Open()
		if e != nil {
			return nil, sig, Invalid
		}
		b, e := bounded(stream, remain)
		stream.Close()
		if e != nil {
			return nil, sig, e
		}
		remain -= int64(len(b))
		if name == "dist/signature.json" {
			if seenProof || len(b) > 1<<20 || json.Unmarshal(b, &sig) != nil {
				return nil, sig, Invalid
			}
			seenProof = true
			continue
		}
		if strings.HasPrefix(name, "dist/starafter-") {
			name = strings.TrimPrefix(name, "dist/")
		} else if strings.HasPrefix(name, "starafter-") {
			return nil, sig, Invalid
		}
		if hashes[name] != "" {
			return nil, sig, Invalid
		}
		hashes[name] = Hash(b)
		if name == asset {
			exe = b
		}
	}
	if version == "" {
		version = sig.Manifest.Version
	}
	if len(exe) == 0 || sig.Verify(floor, version, system) != nil || len(hashes) != len(sig.Manifest.SHA256) {
		return nil, sig, Invalid
	}
	for n, h := range hashes {
		if sig.Manifest.SHA256[n] != h {
			return nil, sig, Invalid
		}
	}
	return exe, sig, nil
}
func readPolicy(b []byte, prev Trust) (Trust, error) {
	var t Trust
	if json.Unmarshal(b, &t) != nil || !t.Authentic(Root) || t.Policy.Epoch < prev.Policy.Epoch || t.Policy.Epoch == prev.Policy.Epoch && t.Signature != prev.Signature {
		return prev, Invalid
	}
	return t, nil
}
func Upgrade(ctx context.Context, home, current, offline string, preview, check bool, out io.Writer, l local.Lang) error {
	return upgrade(ctx, home, current, offline, preview, check, out, l, fetch)
}
func upgrade(ctx context.Context, home, current, offline string, preview, check bool, out io.Writer, l local.Lang, fetch func(context.Context, string, int64) ([]byte, error)) error {
	floor, e := readPolicy(initial, Trust{})
	if e != nil {
		return errors.New(l.Text("No release root configured. Use an official signed build.", "尚未配置正式根公钥，请使用官方签名版本。"))
	}
	cache := filepath.Join(home, ".starafter", "trust.json")
	saved, e := local.Read(cache)
	if e != nil {
		return e
	}
	if saved != nil {
		var prev Trust
		if json.Unmarshal(saved, &prev) != nil || !prev.Authentic(Root) {
			return Invalid
		}
		if prev.Policy.Epoch >= floor.Policy.Epoch {
			floor, e = readPolicy(saved, floor)
			if e != nil {
				return e
			}
		}
	}
	system := runtime.GOOS
	var version string
	var raw []byte
	if offline != "" {
		f, e := os.Open(offline)
		if e != nil {
			return e
		}
		defer f.Close()
		raw, e = bounded(f, limit)
		if e != nil {
			return e
		}
	} else {
		pol, e := fetch(ctx, "https://raw.githubusercontent.com/"+repository+"/main/internal/update/trust.json", 1<<20)
		if e != nil {
			return e
		}
		floor, e = readPolicy(pol, floor)
		if e != nil {
			return e
		}
		if !preview && !check {
			if e = remember(ctx, cache, floor); e != nil {
				return e
			}
		}
		meta, e := fetch(ctx, "https://api.github.com/repos/"+repository+"/releases/latest", 1<<20)
		if e != nil {
			return e
		}
		var rel struct {
			Tag               string `json:"tag_name"`
			Draft, Prerelease bool
		}
		if json.Unmarshal(meta, &rel) != nil || rel.Draft || rel.Prerelease || !strings.HasPrefix(rel.Tag, "v") {
			return Invalid
		}
		version = strings.TrimPrefix(rel.Tag, "v")
		if !Stable(version) {
			return Invalid
		}
		if version == current {
			fmt.Fprintln(out, l.Text("Already current.", "已是最新版。"))
			return nil
		}
		if !Newer(version, current) {
			return Invalid
		}
		name := Bundle(version, system)
		base := "https://github.com/" + repository + "/releases/download/" + rel.Tag + "/"
		proof, e := fetch(ctx, base+name+".sig.json", 1<<20)
		if e != nil {
			return e
		}
		var s Signed
		if json.Unmarshal(proof, &s) != nil || s.Verify(floor, version, system) != nil || s.Trust.Signature != floor.Signature || len(s.Manifest.SHA256[name]) != 64 {
			return Invalid
		}
		if check {
			fmt.Fprintln(out, current, "→", version, system)
			return nil
		}
		raw, e = fetch(ctx, base+name, limit)
		if e != nil {
			return e
		}
		if Hash(raw) != s.Manifest.SHA256[name] {
			return Invalid
		}
	}
	exe, s, e := unpack(raw, floor, version, system, runtime.GOARCH)
	if e != nil {
		return e
	}
	version = s.Manifest.Version
	if s.Trust.Policy.Epoch < floor.Policy.Epoch {
		return Invalid
	}
	if !Newer(version, current) {
		return errors.New(l.Text("Only newer stable versions are allowed.", "仅允许升级到更高的正式版本。"))
	}
	fmt.Fprintln(out, current, "→", version, system, runtime.GOARCH)
	if check {
		return nil
	}
	if !preview {
		if e = remember(ctx, cache, s.Trust); e != nil {
			return e
		}
	}
	dir, e := os.MkdirTemp("", "starafter-upgrade-")
	if e != nil {
		return e
	}
	defer os.Remove(dir)
	path := filepath.Join(dir, Asset(system, runtime.GOARCH))
	defer os.Remove(path)
	if e = local.Atomic(path, exe, 0700); e != nil {
		return e
	}
	args := []string{"install", "--existing"}
	if preview {
		args = append(args, "--dry-run")
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdout = out
	cmd.Stderr = out
	return cmd.Run()
}
func remember(ctx context.Context, path string, t Trust) error {
	return local.Locked(ctx, path+".lock", func() error {
		b, e := local.Read(path)
		if e != nil {
			return e
		}
		raw, _ := json.Marshal(t)
		if b != nil {
			prev, e := readPolicy(b, Trust{})
			if e != nil {
				return e
			}
			if _, e = readPolicy(raw, prev); e != nil {
				return e
			}
		}
		return local.Atomic(path, raw, 0600)
	})
}
