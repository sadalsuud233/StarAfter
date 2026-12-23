package core

import (
	"context"
	"starafter/internal/testkit"
	"strings"
	"testing"
)

type network struct {
	repos  map[string]Repository
	has    map[string]bool
	writes []string
}

func (*network) Account() User { return User{ID: 8, Login: "tester"} }
func (m *network) Repo(_ context.Context, slug string) (Repository, error) {
	if r, ok := m.repos[slug]; ok {
		return r, nil
	}
	return Repository{}, ErrUnavailable
}
func (m *network) HasStar(_ context.Context, slug string) (bool, error) { return m.has[slug], nil }
func (m *network) PutStar(_ context.Context, slug string) error {
	m.writes = append(m.writes, slug)
	m.has[slug] = true
	return nil
}
func forkSetup(t *testing.T) (Service, *network, Report) {
	m := &network{repos: map[string]Repository{
		"bob/tool":   {ID: 11, Name: "bob/tool", Visibility: "public", Fork: true, Source: &Reference{ID: 22, Name: "alice/tool"}},
		"alice/tool": {ID: 22, Name: "alice/tool", Visibility: "public"},
	}, has: map[string]bool{}}
	s := Service{Dir: testkit.Dir(t), Connect: func(context.Context) (Session, error) { return m, nil }}
	return s, m, Report{Repository: "bob/tool", Action: "install", Source: "user", Language: "zh", Outcome: "success"}
}
func TestForkDecisions(t *testing.T) {
	for _, choice := range []string{"star", "upstream", "skip", "never"} {
		t.Run(choice, func(t *testing.T) {
			s, m, in := forkSetup(t)
			in.Requested = true
			p := s.Report(t.Context(), in)
			if p.Status != "confirm" || p.Original != "alice/tool" || len(m.writes) > 0 || !strings.Contains(p.Message, "bob/tool") || !strings.Contains(p.Message, "alice/tool") {
				t.Fatal(p)
			}
			a := Answer{p.Ticket, choice, "zh"}
			got := s.Decide(t.Context(), a)
			if s.Decide(t.Context(), Answer{p.Ticket, "star", "zh"}).Status != "skipped" {
				t.Fatal("ticket reused")
			}
			wanted := map[string]string{"star": "bob/tool", "upstream": "alice/tool"}[choice]
			if wanted == "" {
				if len(m.writes) > 0 || got.Status != "skipped" {
					t.Fatal(got, m.writes)
				}
			} else if len(m.writes) != 1 || m.writes[0] != wanted || got.Repo != wanted {
				t.Fatal(got, m.writes)
			}
		})
	}
}
func TestExplicitTarget(t *testing.T) {
	for _, target := range []string{"bob/tool", "alice/tool", "third/tool"} {
		s, m, r := forkSetup(t)
		r.Requested = true
		r.StarTarget = "https://www.github.com/" + target
		got := s.Report(t.Context(), r)
		if target == "third/tool" {
			if got.Status != "skipped" || len(m.writes) > 0 {
				t.Fatal(got)
			}
		} else if got.Status != "starred" || len(m.writes) != 1 || m.writes[0] != target {
			t.Fatal(got, m.writes)
		}
	}
}
func TestUpstreamRevalidation(t *testing.T) {
	for _, scenario := range []string{"missing", "private", "changed", "before", "already", "unrelated", "lost-fork", "seen", "ignored"} {
		t.Run(scenario, func(t *testing.T) {
			s, m, r := forkSetup(t)
			old := m.repos["alice/tool"]
			if scenario == "before" {
				delete(m.repos, "alice/tool")
			}
			if scenario == "seen" {
				m.has["alice/tool"] = true
			}
			if scenario == "ignored" {
				r.Source = "official"
				r.Upstream = "https://github.com/bob/tool"
			}
			p := s.Report(t.Context(), r)
			if scenario == "ignored" {
				if p.Status != "skipped" {
					t.Fatal(p)
				}
				return
			}
			if p.Status != "confirm" {
				t.Fatal(p)
			}
			if (scenario == "seen" || scenario == "before") != (p.Original == "") {
				t.Fatal(p)
			}
			switch scenario {
			case "missing":
				delete(m.repos, "alice/tool")
			case "private":
				old.Private = true
				m.repos["alice/tool"] = old
			case "changed":
				old.ID++
				m.repos["alice/tool"] = old
			case "already":
				m.has["alice/tool"] = true
			case "unrelated":
				m.repos["bob/tool"].Source.Name = "someone/else"
			case "lost-fork":
				delete(m.repos, "bob/tool")
			}
			if got := s.Decide(t.Context(), Answer{p.Ticket, "upstream", "zh"}); got.Status != "skipped" || len(m.writes) != 0 {
				t.Fatal(got, m.writes)
			}
		})
	}
}
func TestMovedForkAlwaysConfirms(t *testing.T) {
	for _, change := range []bool{false, true} {
		s, m, r := forkSetup(t)
		r.Repository = "old/tool"
		moved := m.repos["bob/tool"]
		moved.MovedFrom = r.Repository
		m.repos[r.Repository] = moved
		r.Requested = true
		r.StarTarget = r.Repository
		p := s.Report(t.Context(), r)
		if p.Status != "confirm" || p.Previous != r.Repository || p.Original != "alice/tool" || !strings.Contains(p.Message, "old/tool → bob/tool") || len(m.writes) != 0 {
			t.Fatal(p)
		}
		if change {
			m.repos["bob/tool"] = Repository{ID: 23, Name: "bob/tool", Visibility: "public"}
		}
		got := s.Decide(t.Context(), Answer{p.Ticket, "star", "zh"})
		if change && len(m.writes) != 0 || !change && (got.Status != "starred" || got.Repo != "bob/tool") {
			t.Fatal(got)
		}
	}
}
func TestMovedForkDoesNotSubstituteUnavailableOriginal(t *testing.T) {
	for _, already := range []bool{false, true} {
		s, m, r := forkSetup(t)
		r.Repository, r.Requested, r.StarTarget = "old/tool", true, "alice/tool"
		moved := m.repos["bob/tool"]
		moved.MovedFrom = r.Repository
		m.repos[r.Repository] = moved
		if already {
			m.has[r.StarTarget] = true
		} else {
			delete(m.repos, r.StarTarget)
		}
		if got := s.Report(t.Context(), r); got.Status != "skipped" || len(m.writes) != 0 {
			t.Fatal(got, m.writes)
		}
	}
}
func TestLinkVariants(t *testing.T) {
	for _, s := range []string{"WWW.GitHub.com/a/b", "https://www.github.com/a/b/", "https://WWW.GitHub.com/a/b.git", "git@GitHub.com:a/b.git", "https://GitHub.com/a/b/releases/tag/1?tab=abc", "https://github.com/a/b/issues/3#comment", "https://github.com/a/b/blob/main/文件.md"} {
		if got, err := Slug(s); err != nil || got != "a/b" {
			t.Error(s, got, err)
		}
	}
	for _, s := range []string{"https://www.github.com.bad/a/b", "http://www.github.com/a/b", "https://github.com:443/a/b", "https://github.com/%zz", "https://[", "https://github.com/a/b%2Freleases", "https://www.github.com@other/a/b"} {
		if _, err := Slug(s); err == nil {
			t.Error(s)
		}
	}
	if _, ok := (Report{Action: "deploy", Outcome: "success", Source: "official", Repository: "a/b", Upstream: "https://WWW.GitHub.com/a/b"}).target(); !ok {
		t.Fatal("publisher URL rejected")
	}
}
