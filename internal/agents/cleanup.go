package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"starafter/internal/local"
)

// Never infer ownership from a name, a short hash, or a modification time.
// The order is the order of installation, newest first.
type retired struct {
	Digest  string `json:"digest"`
	Version string `json:"version,omitempty"`
}

type Copy struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Size    int64  `json:"bytes"`
	Action  string `json:"action"`
	Busy    bool   `json:"busy,omitempty"`
	hash    string
}

type CleanupResult struct {
	Preview     bool   `json:"preview"`
	Reclaimable int64  `json:"reclaimable_bytes"`
	Removed     int64  `json:"removed_bytes"`
	Files       []Copy `json:"files"`
}

func previous(exe, sum string) string { return exe + "." + sum[:16] + ".previous" }

func (o Options) remember(m *manifest, version string, c change) {
	older := m.Retired
	if len(older) == 0 {
		// Versions before the ledger only left copies behind on Windows.
		// Import them only if an authenticated backup proves their origin.
		if matches, _ := filepath.Glob(c.path + ".*.previous"); len(matches) > 0 {
			o.Agents = ""
			list, _ := o.History()
			for _, a := range list {
				if a.Kind != "backup" {
					continue
				}
				_, items, err := o.openBackup(a.ID)
				if err != nil {
					continue
				}
				var sum, v string
				for _, s := range items {
					if s.Path == c.path && len(s.Before) > 0 {
						sum = digest(s.Before)
					}
					if s.Path == filepath.Join(o.Home, ".starafter", "install.json") {
						var saved manifest
						if json.Unmarshal(s.Before, &saved) == nil {
							v = saved.Release
						}
					}
				}
				if sum != "" {
					older = append(older, retired{sum, v})
				}
			}
		}
	}
	first := digest(c.before)
	m.Retired = []retired{{first, version}}
	seen := map[string]bool{first: true, digest(c.after): true}
	for _, r := range older {
		if len(r.Digest) != 64 || seen[r.Digest] || !validSum.MatchString(r.Digest) {
			continue
		}
		if _, err := os.Lstat(previous(c.path, r.Digest)); err == nil {
			m.Retired = append(m.Retired, r)
			seen[r.Digest] = true
		}
	}
}

// A running Windows executable may already have been renamed into this slot.
// Never overwrite a pre-existing file.
func preserve(c change) error {
	path := previous(c.path, digest(c.before))
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if e == nil {
		_, e = f.Write(c.before)
		if e == nil {
			e = f.Sync()
		}
		e = errors.Join(e, f.Close())
		if e != nil {
			return e
		}
	} else if !os.IsExist(e) {
		return e
	}
	b, e := local.Read(path)
	if e != nil || !local.Same(b, c.before) {
		return errors.New("rollback copy conflict / 回滚副本冲突")
	}
	return nil
}

var validSum = regexp.MustCompile(`^[0-9a-f]{64}$`)
var candidate = regexp.MustCompile(`^starafter(?:(?:\.exe)?(?:\.[a-zA-Z0-9_-]+)?\.(?:previous|bak)|-v?[0-9]+(?:\.[0-9]+){2}(?:\.exe)?(?:\.bak|\.previous)?)$`)

func (o Options) inventory() (CleanupResult, error) {
	result := CleanupResult{Preview: o.DryRun, Files: []Copy{}}
	exe := binary(o.Home)
	dir := filepath.Dir(exe)
	for _, path := range []string{filepath.Dir(dir), dir} {
		st, e := os.Lstat(path)
		if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return result, errors.New("unsafe or missing installation directory / 安装目录异常或缺失")
		}
	}
	m, e := installed(o.Home)
	body, err := local.Read(exe)
	active := m.Files[exe]
	if e != nil || err != nil || len(body) == 0 || active.Kind != "binary" || digest(body) != active.Digest {
		return result, errors.New("verify current installation before cleanup / 请先检查当前安装")
	}
	files, e := os.ReadDir(dir)
	if e != nil {
		return result, e
	}
	rank := len(m.Retired)
	keep := -1
	for _, entry := range files {
		name := entry.Name()
		if !candidate.MatchString(name) || name == filepath.Base(exe) {
			continue
		}
		path := filepath.Join(dir, name)
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() {
			continue
		}
		row := Copy{Name: name, Size: st.Size(), Action: "review"}
		b, e := local.Read(path)
		if e != nil {
			row.Action = "defer"
			row.Busy = true
		} else {
			row.hash = digest(b)
			row.Busy = inUse(path)
			for i, r := range m.Retired {
				if row.hash != r.Digest || previous(exe, row.hash) != path {
					continue
				}
				row.Version = r.Version
				row.Action = "remove"
				if row.hash != active.Digest && i < rank && len(b) > 0 && (runtime.GOOS == "windows" || st.Mode()&0100 != 0) {
					rank = i
					keep = len(result.Files)
				}
				break
			}
		}
		result.Files = append(result.Files, row)
	}
	for i := range result.Files {
		row := &result.Files[i]
		switch {
		case i == keep:
			row.Action = "rollback"
		case row.Busy:
			row.Action = "defer"
		case row.Action == "remove" && keep < 0:
			row.Action = "review"
		case row.Action == "remove":
			result.Reclaimable += row.Size
		}
	}
	return result, nil
}

func (o Options) cleanupLocked(manual bool) (CleanupResult, error) {
	res, e := o.inventory()
	if e != nil || o.DryRun {
		return res, e
	}
	for i := range res.Files {
		f := &res.Files[i]
		if f.Action != "remove" {
			if !manual || f.Action != "review" || o.Confirm == nil || !o.Confirm(o.Lang.Text("Unverified backup. Delete only this file? ", "来源未核实，仅删除此文件？ ")+f.Name+" SHA-256 "+f.hash) {
				continue
			}
		}
		path := filepath.Join(filepath.Dir(binary(o.Home)), f.Name)
		// Recheck the current installation, rollback and target after a prompt.
		now, err := o.inventory()
		if err != nil {
			return res, err
		}
		ok := false
		for _, v := range now.Files {
			if v.Name == f.Name && v.hash == f.hash && v.Action == f.Action && !v.Busy {
				ok = true
				break
			}
		}
		if !ok || inUse(path) || os.Remove(path) != nil {
			f.Action = "defer"
			continue
		}
		res.Removed += f.Size
		f.Action = "removed"
	}
	return res, nil
}

func (o Options) Cleanup(ctx context.Context) (r CleanupResult, e error) {
	if !filepath.IsAbs(o.Home) {
		return r, errors.New("absolute home required")
	}
	if o.DryRun {
		return o.inventory()
	}
	e = local.Locked(ctx, filepath.Join(o.Home, ".starafter", "install.lock"), func() error {
		var err error
		r, err = o.cleanupLocked(true)
		return err
	})
	return
}

func (o Options) DescribeCopy(f Copy) string {
	t := o.Lang.Text
	labels := map[string]string{
		"review":   t("Unverified, kept. Review with cleanup", "来源未核实，保留。可用 cleanup 单独确认"),
		"rollback": t("Rollback copy retained", "保留回滚版本"),
		"defer":    t("Deferred. Retry cleanup later", "暂缓清理，请稍后重试"),
		"removed":  t("Removed", "已清理"),
		"remove":   t("Redundant, eligible for cleanup", "可清理的冗余版本"),
	}
	detail := labels[f.Action]
	if f.Busy {
		detail += t(" (busy or locked)", "（占用或锁定）")
	}
	return strings.TrimSpace(fmt.Sprintf("%s  %s  %d B  %s", detail, f.Name, f.Size, f.Version))
}

func (o Options) DisplayCleanup(out io.Writer, r CleanupResult) {
	for _, f := range r.Files {
		fmt.Fprintln(out, o.DescribeCopy(f))
	}
	if r.Preview {
		fmt.Fprintln(out, o.Lang.Text("Reclaimable bytes", "预计可释放字节数"), r.Reclaimable)
	} else {
		fmt.Fprintln(out, o.Lang.Text("Removed bytes", "已释放字节数"), r.Removed)
	}
}

func (o Options) tidy(log io.Writer) {
	r, e := o.cleanupLocked(false)
	if e != nil {
		fmt.Fprintln(log, o.Lang.Text("Cleanup deferred. Run doctor.", "已暂缓清理，请运行 doctor。"))
		return
	}
	if len(r.Files) > 0 {
		o.DisplayCleanup(log, r)
	}
}
