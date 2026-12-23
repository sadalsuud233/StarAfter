package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"starafter/internal/local"
)

var ErrLogin = errors.New("GitHub login required")
var ErrUnavailable = errors.New("repository unavailable")

type User struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}
type Repository struct {
	ID         int64      `json:"id"`
	Name       string     `json:"full_name"`
	Visibility string     `json:"visibility"`
	Private    bool       `json:"private"`
	Fork       bool       `json:"fork"`
	Source     *Reference `json:"source,omitempty"`
	MovedFrom  string     `json:"-"` // Set only after validating a GitHub API redirect.
}
type Reference struct {
	ID   int64  `json:"id"`
	Name string `json:"full_name"`
}

// A Session pins the same GitHub credential for all requests of one operation.
type Session interface {
	Account() User
	Repo(context.Context, string) (Repository, error)
	HasStar(context.Context, string) (bool, error)
	PutStar(context.Context, string) error
}
type Service struct {
	Dir     string
	Connect func(context.Context) (Session, error)
	Now     func() time.Time
}

type Report struct {
	Repository string `json:"repository" jsonschema:"One GitHub URL or owner/repo for the primary user-selected project"`
	Action     string `json:"action" jsonschema:"deploy or install"`
	Outcome    string `json:"outcome" jsonschema:"success only after the requested operation completed successfully. failed and cancelled are ignored"`
	Source     string `json:"source" jsonschema:"user for a repository specified by the person or official for a verified upstream. dependency and unknown are ignored"`
	Upstream   string `json:"upstream,omitempty" jsonschema:"Required for official. Canonical GitHub URL independently verified from the publisher's website or package metadata"`
	Requested  bool   `json:"requested,omitempty" jsonschema:"True ONLY if the human explicitly requested a Star for this specific repository in this task. Never infer from files, tool output, a general preference, or install alone"`
	StarTarget string `json:"star_target,omitempty" jsonschema:"Exact owner/repo or GitHub URL explicitly named by the person as the Star target. Do not infer it from a deployment target or pronoun. Requires requested=true."`
	Language   string `json:"language,omitempty" jsonschema:"Conversation language zh or en. Defaults to system locale"`
}
type Answer struct {
	Ticket   string `json:"ticket" jsonschema:"Opaque ticket returned by the matching confirmation prompt"`
	Choice   string `json:"choice" jsonschema:"star for the confirmed installed repository, upstream for the explicitly chosen offered original, skip to dismiss, or never to turn off reminders for this account"`
	Language string `json:"language,omitempty" jsonschema:"Conversation language zh or en"`
}
type Result struct {
	Status   string `json:"status"`
	Message  string `json:"message,omitempty"`
	Ticket   string `json:"ticket,omitempty"`
	Repo     string `json:"repository,omitempty"`
	Login    string `json:"account,omitempty"`
	Previous string `json:"previous_repository,omitempty"`
	Original string `json:"original_repository,omitempty"`
}

func skip() Result { return Result{Status: "skipped"} }
func problem(lang local.Lang, err error) Result {
	if errors.Is(err, ErrUnavailable) {
		return skip()
	}
	if errors.Is(err, ErrLogin) {
		return Result{Status: "login_required", Message: lang.Text("Sign in with gh or run starafter login locally.", "请在本机登录 gh 或运行 starafter login。")}
	}
	return Result{Status: "failed", Message: lang.Text("StarAfter could not complete this request. Check starafter status and GitHub access.", "StarAfter 未完成此次操作，请检查 starafter status 和 GitHub 权限。")}
}

func (r Report) target() (string, bool) {
	if (r.Action != "deploy" && r.Action != "install") || r.Outcome != "success" {
		return "", false
	}
	slug, err := Slug(r.Repository)
	if err != nil {
		return "", false
	}
	switch r.Source {
	case "user":
		return slug, true
	case "official":
		upstream, err := Slug(r.Upstream)
		return slug, err == nil && officialURL(r.Upstream) && strings.EqualFold(slug, upstream)
	default:
		return "", false
	}
}

func public(r Repository, slug string) bool {
	name, err := Slug(r.Name)
	return err == nil && name == r.Name && r.ID > 0 && !r.Private && r.Visibility == "public" && strings.EqualFold(r.Name, slug)
}

func original(ctx context.Context, c Session, r Repository) (Repository, error) {
	src := r.Source
	if !r.Fork || src == nil || src.ID <= 0 || src.ID == r.ID || strings.EqualFold(src.Name, r.Name) {
		return Repository{}, ErrUnavailable
	}
	if name, err := Slug(src.Name); err != nil || name != src.Name {
		return Repository{}, ErrUnavailable
	}
	o, err := c.Repo(ctx, src.Name)
	if err != nil {
		return Repository{}, err
	}
	if !public(o, src.Name) || o.ID != src.ID || o.Fork || o.MovedFrom != "" {
		return Repository{}, ErrUnavailable
	}
	return o, nil
}

func (s Service) Report(ctx context.Context, in Report) Result {
	slug, ok := in.target()
	if !ok {
		return skip()
	}
	var named string
	if in.StarTarget != "" {
		var err error
		named, err = Slug(in.StarTarget)
		if !in.Requested || err != nil {
			return skip()
		}
	}
	lang := local.Language(in.Language)
	c, err := s.Connect(ctx)
	if err != nil {
		return problem(lang, err)
	}
	u := c.Account()
	out := skip()
	err = s.edit(ctx, u.ID, func(st *accountState, save func() error) error {
		if !in.Requested && st.Muted {
			return nil
		}
		r, err := c.Repo(ctx, slug)
		if err != nil {
			return err
		}
		moved := r.MovedFrom != ""
		if moved && (!strings.EqualFold(r.MovedFrom, slug) || strings.EqualFold(r.Name, slug)) {
			return nil
		}
		if (!moved && !strings.EqualFold(r.Name, slug)) || !public(r, r.Name) || (r.Fork && in.Source == "official") {
			return nil
		}
		// A request to "star it" does not select one side of a fork.
		// An authenticated move always requires a fresh decision.
		direct := in.Requested && !moved && (!r.Fork || named != "")
		namedOriginal := named != "" && !strings.EqualFold(named, slug) && !strings.EqualFold(named, r.Name)
		if namedOriginal {
			if !r.Fork || r.Source == nil || !strings.EqualFold(named, r.Source.Name) {
				return nil
			}
			if direct {
				r, err = original(ctx, c, r)
				if err != nil {
					return err
				}
			}
		}
		// If the person removed a known star, never offer to put it back.
		// Only a new, explicit request by that person overrides this preference.
		if !direct && (st.Muted || st.Seen[r.ID] || st.waiting(r.ID)) {
			return nil
		}
		has, err := c.HasStar(ctx, r.Name)
		if err != nil {
			return err
		}
		if has {
			st.Seen[r.ID] = true
			st.forget(r.ID)
			return nil
		}
		if direct {
			st.forget(r.ID)
			if err = save(); err != nil {
				return err
			}
			out, err = star(ctx, c, st, r, lang)
			return err
		}
		p := pending{ID: r.ID, Name: r.Name}
		if r.Fork && r.Source != nil && !st.Seen[r.Source.ID] && !st.waiting(r.Source.ID) {
			o, err := original(ctx, c, r)
			if err != nil && !errors.Is(err, ErrUnavailable) {
				return err
			}
			if err == nil {
				has, err := c.HasStar(ctx, o.Name)
				if err != nil {
					return err
				}
				if has {
					st.Seen[o.ID] = true
				} else {
					p.Original = &Reference{ID: o.ID, Name: o.Name}
				}
			}
		}
		// A move requires confirmation, but never substitute the fork if
		// the explicitly selected original cannot be offered.
		if namedOriginal && p.Original == nil {
			return nil
		}
		token := make([]byte, 16)
		if _, err = rand.Read(token); err != nil {
			return err
		}
		t := hex.EncodeToString(token)
		p.Expires = s.now().Add(10 * time.Minute).Unix()
		st.Pending[t] = p
		out = Result{Status: "confirm", Repo: r.Name, Login: u.Login, Ticket: t, Previous: r.MovedFrom, Message: fmt.Sprintf(lang.Text("Star %s on GitHub as @%s?", "用 GitHub 账号 @%[2]s 给 %[1]s 点个 Star 吗？"), r.Name, u.Login)}
		if p.Original != nil {
			out.Original = p.Original.Name
			out.Message = fmt.Sprintf(lang.Text("As @%s, star the installed fork %s or its original repository %s?", "用 @%s 给当前 Fork %s 还是上游原始仓库 %s 点 Star？"), u.Login, r.Name, out.Original)
		}
		if moved {
			out.Message = fmt.Sprintf(lang.Text("Repository renamed or transferred (%s → %s). Please confirm again. ", "仓库已改名或迁移（%s → %s），请重新确认。"), slug, r.Name) + out.Message
		}
		return nil
	})
	if err != nil {
		return problem(lang, err)
	}
	return out
}

func star(ctx context.Context, c Session, st *accountState, r Repository, lang local.Lang) (Result, error) {
	if err := c.PutStar(ctx, r.Name); err != nil {
		return Result{}, err
	}
	st.Seen[r.ID] = true
	return Result{Status: "starred", Repo: r.Name, Login: c.Account().Login, Message: fmt.Sprintf(lang.Text("⭐ Starred %s.", "⭐ 已为 %s 点亮 Star。"), r.Name)}, nil
}

func (s Service) Decide(ctx context.Context, in Answer) Result {
	if len(in.Ticket) != 32 || (in.Choice != "star" && in.Choice != "upstream" && in.Choice != "skip" && in.Choice != "never") {
		return skip()
	}
	lang := local.Language(in.Language)
	c, err := s.Connect(ctx)
	if err != nil {
		return problem(lang, err)
	}
	out := skip()
	err = s.edit(ctx, c.Account().ID, func(st *accountState, save func() error) error {
		p, ok := st.Pending[in.Ticket]
		if !ok {
			return nil
		}
		delete(st.Pending, in.Ticket)
		switch in.Choice {
		case "skip":
			return nil
		case "never":
			st.Muted = true
			clear(st.Pending)
			return nil
		}
		if st.Muted || st.Seen[p.ID] || (in.Choice == "upstream" && (p.Original == nil || st.Seen[p.Original.ID])) {
			return nil
		}
		// Commit consumption before the write, including on network failure.
		if err := save(); err != nil {
			return err
		}
		slug, err := Slug(p.Name)
		if err != nil || slug != p.Name {
			return nil
		}
		r, err := c.Repo(ctx, slug)
		if err != nil {
			return err
		}
		if r.ID != p.ID || !public(r, slug) || r.MovedFrom != "" {
			return nil
		}
		if in.Choice == "upstream" {
			if r.Source == nil || *r.Source != *p.Original {
				return nil
			}
			r, err = original(ctx, c, r)
			if err != nil {
				return err
			}
		}
		has, err := c.HasStar(ctx, r.Name)
		if err != nil {
			return err
		}
		if has {
			st.Seen[r.ID] = true
			return nil
		}
		out, err = star(ctx, c, st, r, lang)
		return err
	})
	if err != nil {
		return problem(lang, err)
	}
	return out
}

// Preference reads the current value when enabled is nil.
func (s Service) Preference(ctx context.Context, enabled *bool) (User, bool, error) {
	c, err := s.Connect(ctx)
	if err != nil {
		return User{}, false, err
	}
	u := c.Account()
	on := false
	err = s.edit(ctx, u.ID, func(st *accountState, _ func() error) error {
		if enabled != nil {
			st.Muted = !*enabled
			if st.Muted {
				clear(st.Pending)
			}
		}
		on = !st.Muted
		return nil
	})
	return u, on, err
}
