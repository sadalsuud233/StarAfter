package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"starafter/internal/testkit"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fake struct {
	user     User
	repo     Repository
	mu       sync.Mutex
	has      bool
	failure  error
	puts     int
	connects atomic.Int32
}

func (f *fake) Account() User                                    { return f.user }
func (f *fake) Repo(context.Context, string) (Repository, error) { return f.repo, nil }
func (f *fake) HasStar(context.Context, string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.has, nil
}
func (f *fake) PutStar(context.Context, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.puts++
	if f.failure != nil {
		return f.failure
	}
	f.has = true
	return nil
}
func setup(t *testing.T) (Service, *fake, Report) {
	t.Helper()
	f := &fake{user: User{7, "alice"}, repo: Repository{ID: 42, Name: "Org/Tool", Visibility: "public"}}
	s := Service{Dir: testkit.Dir(t), Connect: func(context.Context) (Session, error) { f.connects.Add(1); return f, nil }}
	return s, f, Report{Repository: "org/tool", Action: "install", Source: "user", Outcome: "success", Language: "zh"}
}

func TestSlug(t *testing.T) {
	for _, in := range []string{"a/b", "a/b.git", "github.com/a/b", "https://github.com/a/b.git", "git@github.com:a/b.git", "ssh://git@github.com/a/b.git", "git+https://github.com/a/b.git", "https://GitHub.com/a/b/releases/tag/1.0?x=1", "https://github.com/a/b/tree/main/f"} {
		if s, err := Slug(in); err != nil || s != "a/b" {
			t.Errorf("%s => %s %v", in, s, err)
		}
	}
	for _, in := range []string{"http://github.com/a/b", "https://github.com.evil/a/b", "https://github.com@evil.org/a/b", "https://foo@github.com/a/b", "https://github.com/a%2Fb/c", "https://github.com/a/../secret", "a/..", "a/b;rm", "a/b/c", "a/b?token=no", "a/b#fragment", "a/b\nc/d", "https://github.com/a", "git@other.org:a/b", "//github.com/a/b", "a//c", "a/."} {
		if s, err := Slug(in); err == nil {
			t.Errorf("accepted %q as %s", in, s)
		}
	}
}
func TestNoNetworkOnIneligibleEvents(t *testing.T) {
	s, f, r := setup(t)
	r.Requested = true
	for _, change := range []func(*Report){
		func(r *Report) { r.Outcome = "failed" }, func(r *Report) { r.Outcome = "cancelled" }, func(r *Report) { r.Outcome = "" },
		func(r *Report) { r.Action = "clone" }, func(r *Report) { r.Action = "download" }, func(r *Report) { r.Source = "dependency" },
		func(r *Report) { r.Source = "unknown" }, func(r *Report) { r.Source = "official"; r.Upstream = "https://github.com/someone/else" },
		func(r *Report) { r.Repository = "evil.com/owner/repo" },
	} {
		c := r
		change(&c)
		if got := s.Report(t.Context(), c); got.Status != "skipped" {
			t.Fatal(got)
		}
	}
	if f.connects.Load() != 0 {
		t.Fatal("connected to GitHub")
	}
}
func TestVisibilityAndPublisher(t *testing.T) {
	for _, change := range []func(*Repository){
		func(r *Repository) { r.Private = true }, func(r *Repository) { r.Visibility = "internal" }, func(r *Repository) { r.Visibility = "" }, func(r *Repository) { r.Fork = true }, func(r *Repository) { r.ID = 0 }, func(r *Repository) { r.Name = "someone/else" },
	} {
		s, f, r := setup(t)
		r.Source = "official"
		r.Upstream = "https://github.com/org/tool"
		r.Requested = true
		change(&f.repo)
		if got := s.Report(t.Context(), r); got.Status != "skipped" || f.puts > 0 {
			t.Fatal(got)
		}
	}
	s, f, r := setup(t)
	r.Action = "deploy"
	r.Requested = true
	r.Source = "official"
	r.Upstream = "https://github.com/Org/Tool"
	if got := s.Report(t.Context(), r); got.Status != "starred" || f.puts != 1 {
		t.Fatal(got)
	}
}
func TestOneTimeApprovalAndManualUnstar(t *testing.T) {
	ctx := t.Context()
	s, f, r := setup(t)
	p := s.Report(ctx, r)
	if p.Status != "confirm" || p.Ticket == "" || f.puts != 0 || !strings.Contains(p.Message, "@alice") || !strings.Contains(p.Message, "Org/Tool") {
		t.Fatal(p)
	}
	if p2 := s.Report(ctx, r); p2.Status != "skipped" {
		t.Fatal(p2)
	}
	a := Answer{p.Ticket, "star", "zh"}
	if got := s.Decide(ctx, a); got.Status != "starred" || !strings.Contains(got.Message, "已为") {
		t.Fatal(got)
	}
	f.has = false
	if s.Decide(ctx, a).Status != "skipped" || s.Report(ctx, r).Status != "skipped" || f.puts != 1 {
		t.Fatal("replay or automatic re-star")
	}
	body, _ := os.ReadFile(filepath.Join(s.Dir, "account-7.json"))
	if strings.Contains(string(body), "Org/Tool") || strings.Contains(string(body), p.Ticket) {
		t.Fatal("kept completed ticket")
	}
	r.Requested = true
	if s.Report(ctx, r).Status != "starred" || f.puts != 2 {
		t.Fatal("fresh explicit request failed")
	}
}
func TestPreviouslyStarred(t *testing.T) {
	s, f, r := setup(t)
	f.has = true
	if s.Report(t.Context(), r).Status != "skipped" {
		t.Fatal("offered an existing star")
	}
	f.has = false
	if s.Report(t.Context(), r).Status != "skipped" || f.puts != 0 {
		t.Fatal("offered after unstar")
	}
}
func TestReminderScope(t *testing.T) {
	ctx := t.Context()
	s, f, r := setup(t)
	p := s.Report(ctx, r)
	s.Decide(ctx, Answer{p.Ticket, "skip", "en"})
	p = s.Report(ctx, r)
	if p.Status != "confirm" {
		t.Fatal(p)
	}
	s.Decide(ctx, Answer{p.Ticket, "never", "en"})
	if s.Report(ctx, r).Status != "skipped" {
		t.Fatal("ignored never")
	}
	f.user.ID = 8
	if s.Report(ctx, r).Status != "confirm" {
		t.Fatal("another account was muted")
	}
	f.user.ID = 7
	on := true
	if _, v, err := s.Preference(ctx, &on); !v || err != nil {
		t.Fatal(err)
	}
	if s.Report(ctx, r).Status != "confirm" || f.puts != 0 {
		t.Fatal("re-enable failed")
	}
}
func TestTicketChanges(t *testing.T) {
	for _, scenario := range []string{"switched", "private", "renamed", "replaced", "expired", "already", "mute", "bad-ticket", "bad-choice"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := t.Context()
			s, f, r := setup(t)
			now := time.Unix(1234, 0)
			s.Now = func() time.Time { return now }
			a := Answer{s.Report(ctx, r).Ticket, "star", "en"}
			switch scenario {
			case "switched":
				f.user.ID++
			case "private":
				f.repo.Private = true
			case "renamed":
				f.repo.Name = "Org/Other"
			case "replaced":
				f.repo.ID++
			case "expired":
				now = now.Add(10 * time.Minute)
			case "already":
				f.has = true
			case "mute":
				off := false
				s.Preference(ctx, &off)
			case "bad-ticket":
				a.Ticket = strings.Repeat("0", 32)
			case "bad-choice":
				a.Choice = "yes"
			}
			if got := s.Decide(ctx, a); got.Status != "skipped" || f.puts != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestFailureDoesNotReplay(t *testing.T) {
	ctx := t.Context()
	s, f, r := setup(t)
	a := Answer{s.Report(ctx, r).Ticket, "star", "en"}
	f.failure = errors.New("timeout with sensitive details")
	if got := s.Decide(ctx, a); got.Status != "failed" || strings.Contains(got.Message, "sensitive") {
		t.Fatal(got)
	}
	if s.Decide(ctx, a).Status != "skipped" || f.puts != 1 {
		t.Fatal("replayed failed request")
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "account-7.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Requested = true
	if s.Report(ctx, r).Status != "failed" || f.puts != 1 {
		t.Fatal("failed open on corrupt state")
	}
}
func TestConcurrentReports(t *testing.T) {
	s, f, r := setup(t)
	r.Requested = true
	var successes atomic.Int32
	var group sync.WaitGroup
	for range 6 {
		group.Go(func() {
			result := s.Report(t.Context(), r)
			switch result.Status {
			case "starred":
				successes.Add(1)
			case "skipped":
			default:
				t.Errorf("unexpected result %#v", result)
			}
		})
	}
	group.Wait()
	if successes.Load() != 1 || f.puts != 1 {
		t.Fatalf("successes=%d writes=%d", successes.Load(), f.puts)
	}
}
