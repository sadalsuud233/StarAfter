package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"starafter/internal/local"
)

// No prompts, deployment records or credentials. Only repository IDs are
// retained after a decision. Tickets need the displayed name until expiry.
type accountState struct {
	Version int                `json:"version"`
	Muted   bool               `json:"muted,omitempty"`
	Seen    map[int64]bool     `json:"starred,omitempty"`
	Pending map[string]pending `json:"pending,omitempty"`
}
type pending struct {
	ID       int64      `json:"id"`
	Name     string     `json:"name"`
	Expires  int64      `json:"expires"`
	Original *Reference `json:"original,omitempty"`
}

func (p pending) matches(id int64) bool {
	return p.ID == id || (p.Original != nil && p.Original.ID == id)
}

func (s *accountState) waiting(id int64) bool {
	for _, p := range s.Pending {
		if p.matches(id) {
			return true
		}
	}
	return false
}

func (s *accountState) forget(id int64) {
	for k, p := range s.Pending {
		if p.matches(id) {
			delete(s.Pending, k)
		}
	}
}

// Changes are serialized across CLI and MCP processes. No lock is held
// while waiting for a person to answer the confirmation.
func (s Service) edit(ctx context.Context, id int64, fn func(*accountState, func() error) error) error {
	if id <= 0 || s.Dir == "" {
		return errors.New("missing account or state directory")
	}
	path := filepath.Join(s.Dir, fmt.Sprintf("account-%d.json", id))
	return local.Locked(ctx, path+".lock", func() error {
		old, err := local.Read(path)
		if err != nil {
			return err
		}
		st := accountState{Version: 1}
		if old != nil && (json.Unmarshal(old, &st) != nil || st.Version != 1) {
			return errors.New("invalid StarAfter state")
		}
		if st.Seen == nil {
			st.Seen = map[int64]bool{}
		}
		if st.Pending == nil {
			st.Pending = map[string]pending{}
		}
		for k, v := range st.Pending {
			if v.Expires <= s.now().Unix() {
				delete(st.Pending, k)
			}
		}
		save := func() error {
			raw, err := json.MarshalIndent(st, "", "  ")
			if err != nil {
				return err
			}
			raw = append(raw, '\n')
			if local.Same(old, raw) {
				return nil
			}
			if err = local.Atomic(path, raw, 0600); err != nil {
				return err
			}
			old = raw
			return nil
		}
		if err = fn(&st, save); err != nil {
			return err
		}
		return save()
	})
}
func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
