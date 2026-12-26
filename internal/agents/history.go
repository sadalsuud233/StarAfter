package agents

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"starafter/internal/local"
	"strings"
	"time"
)

type snapshot struct {
	Path   string
	Before []byte
	After  string
	Mode   os.FileMode
}
type Archive struct {
	ID     string   `json:"id"`
	Agents []string `json:"agents"`
	Kind   string   `json:"kind"`
	Checks []Check  `json:"checks,omitempty"`
}

func (o Options) archiveDir() string { return filepath.Join(o.Home, ".starafter", "history") }
func (o Options) History() ([]Archive, error) {
	entries, e := os.ReadDir(o.archiveDir())
	if os.IsNotExist(e) {
		return []Archive{}, nil
	}
	if e != nil {
		return nil, e
	}
	result := []Archive{}
	counts := map[string]int{}
	for i := len(entries) - 1; i >= 0; i-- {
		n := entries[i].Name()
		if !strings.HasSuffix(n, ".json") {
			continue
		}
		b, e := local.Read(filepath.Join(o.archiveDir(), n))
		if e != nil {
			return nil, e
		}
		var a Archive
		if json.Unmarshal(b, &a) != nil || a.ID+".json" != n {
			return nil, errors.New("invalid history")
		}
		if o.Agents == "" || o.Agents == "all" || slices.Contains(a.Agents, o.Agents) {
			if o.Agents != "" && o.Agents != "all" {
				counts[a.Kind]++
				if counts[a.Kind] > 5 {
					continue
				}
			}
			result = append(result, a)
		}
	}
	return result, nil
}
func (o Options) purge(all bool) error {
	items, e := o.History()
	if e != nil {
		return e
	}
	count := map[string]int{}
	for _, a := range items {
		keep := false
		for _, name := range a.Agents {
			k := a.Kind + "/" + name
			count[k]++
			if count[k] <= 5 {
				keep = true
			}
		}
		if !keep || all {
			if e = os.Remove(filepath.Join(o.archiveDir(), a.ID+".json")); e != nil {
				return e
			}
		}
	}
	return nil
}
func (o Options) saveHistory(kind string, names []string, checks []Check, data []snapshot) error {
	id := time.Now().UTC().Format("20060102T150405.000000000Z")
	a := Archive{ID: id, Agents: names, Kind: kind, Checks: checks}
	var payload []byte
	if data != nil {
		raw, e := json.Marshal(data)
		if e != nil {
			return e
		}
		payload, e = seal(raw, []byte(id), false)
		if e != nil {
			return fmt.Errorf("backup encryption unavailable, no installation changes / 备份加密不可用，未执行安装变更: %w", e)
		}
	}
	buf, e := json.Marshal(struct {
		Archive
		Ciphertext []byte `json:"ciphertext,omitempty"`
	}{a, payload})
	if e != nil {
		return e
	}
	if e = local.Atomic(filepath.Join(o.archiveDir(), id+".json"), buf, 0600); e != nil {
		return e
	}
	o.Agents = ""
	return o.purge(false)
}
func (o Options) backup(changes []change, names []string) error {
	var data []snapshot
	for _, c := range changes {
		hash := digest(c.after)
		if c.after == nil {
			hash = "-"
		}
		data = append(data, snapshot{c.path, c.before, hash, c.mode})
	}
	if len(data) == 0 {
		return nil
	}
	return o.saveHistory("backup", names, nil, data)
}
func (o Options) ManageHistory(ctx context.Context, action, id string) error {
	return local.Locked(ctx, filepath.Join(o.Home, ".starafter", "install.lock"), func() error {
		if action == "clear" {
			o.Agents = ""
			return o.purge(true)
		}
		if action != "restore" || id == "" || !filepath.IsLocal(id) || filepath.Base(id) != id {
			return errors.New("history restore ID | history clear")
		}
		env, items, e := o.openBackup(id)
		if e != nil {
			return e
		}
		var plan []change
		for _, s := range items {
			now, e := local.Read(s.Path)
			if e != nil {
				return e
			}
			if (now == nil && s.After != "-") || (now != nil && digest(now) != s.After) {
				return errors.New("files changed since backup, restore refused / 文件已变化，停止恢复")
			}
			plan = append(plan, change{s.Path, now, s.Before, s.Mode})
		}
		if e = o.backup(plan, env.Agents); e != nil {
			return e
		}
		return applyAll(plan)
	})
}
func (o Options) openBackup(id string) (Archive, []snapshot, error) {
	var env struct {
		Archive
		Ciphertext []byte
	}
	if id == "" || !filepath.IsLocal(id) || filepath.Base(id) != id {
		return Archive{}, nil, errors.New("invalid backup ID")
	}
	raw, e := local.Read(filepath.Join(o.archiveDir(), id+".json"))
	if e != nil {
		return Archive{}, nil, e
	}
	if json.Unmarshal(raw, &env) != nil || env.Kind != "backup" || env.ID != id {
		return Archive{}, nil, errors.New("invalid backup")
	}
	buf, e := seal(env.Ciphertext, []byte(id), true)
	if e != nil {
		return Archive{}, nil, e
	}
	var items []snapshot
	if json.Unmarshal(buf, &items) != nil {
		return Archive{}, nil, errors.New("invalid snapshot")
	}
	return env.Archive, items, nil
}

func cryptBackup(key, raw, aad []byte, open bool) ([]byte, error) {
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	g, e := cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		return nil, e
	}
	if open {
		return g.Open(nil, nil, raw, aad)
	}
	return g.Seal(nil, nil, raw, aad), nil
}
