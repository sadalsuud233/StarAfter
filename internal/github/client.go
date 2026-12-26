// Package github talks only to GitHub's public API and device endpoints.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/zalando/go-keyring"

	"starafter/internal/core"
)

const (
	service = "StarAfter"
	account = "github.com"
	api     = "https://api.github.com"
)

var client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type session struct {
	token string
	user  core.User
	http  *http.Client
}

func (s *session) Account() core.User { return s.user }

// Do not inherit build automation or repository-supplied tokens in preference
// to the user's own gh session.
func gh(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, "gh", args...)
	c.Env = []string{}
	for _, p := range os.Environ() {
		k, _, _ := strings.Cut(p, "=")
		switch strings.ToUpper(k) {
		case "GH_TOKEN", "GITHUB_TOKEN", "GH_HOST", "GH_DEBUG", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN":
			continue
		}
		c.Env = append(c.Env, p)
	}
	c.Env = append(c.Env, "GH_NO_UPDATE_NOTIFIER=1", "GH_NO_EXTENSION_UPDATE_NOTIFIER=1")
	return c
}

func ghToken(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b, err := gh(ctx, "auth", "token", "--hostname", "github.com").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func HasLocalToken(ctx context.Context) bool { return ghToken(ctx) != "" }
func Connect(ctx context.Context) (core.Session, error) {
	if t := ghToken(ctx); t != "" {
		// Never switch silently to another account on an API error.
		return authenticate(ctx, client, t)
	}
	token, err := keyring.Get(service, account)
	if err != nil || token == "" {
		return nil, core.ErrLogin
	}
	return authenticate(ctx, client, token)
}
func authenticate(ctx context.Context, h *http.Client, token string) (*session, error) {
	s := &session{http: h, token: token}
	code, err := s.do(ctx, http.MethodGet, "/user", &s.user)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK || s.user.ID <= 0 || s.user.Login == "" {
		return nil, core.ErrLogin
	}
	return s, nil
}
func (s *session) do(ctx context.Context, method, path string, out any) (int, error) {
	return s.request(ctx, method, path, out, nil)
}

func (s *session) request(ctx context.Context, method, path string, out any, location *string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, api+path, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("User-Agent", "StarAfter")
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	// Never let net/http forward a credential or a Star write on a redirect.
	h := *s.http
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := h.Do(req)
	if err != nil {
		return 0, errors.New("GitHub connection failed")
	}
	defer res.Body.Close()
	if location != nil {
		*location = res.Header.Get("Location")
	}
	if res.StatusCode == http.StatusUnauthorized {
		return 0, core.ErrLogin
	}
	if res.StatusCode == http.StatusOK && out != nil {
		err = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(out)
	}
	return res.StatusCode, err
}

// Only follow GitHub repository metadata redirects. Reconstruct the API
// path after validation, never use Location as the next request URL.
func repoLocation(raw string) (string, int64, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		u.Opaque != "" || strings.ContainsAny(raw, "%#\\") {
		return "", 0, false
	}
	if !(u.Scheme == "https" && strings.EqualFold(u.Host, "api.github.com")) &&
		!(u.Scheme == "" && u.Host == "" && strings.HasPrefix(raw, "/")) {
		return "", 0, false
	}
	if v, ok := strings.CutPrefix(u.Path, "/repositories/"); ok {
		id, err := strconv.ParseInt(v, 10, 64)
		return u.Path, id, err == nil && id > 0 && strconv.FormatInt(id, 10) == v
	}
	if v, ok := strings.CutPrefix(u.Path, "/repos/"); ok {
		name, err := core.Slug(v)
		return u.Path, 0, err == nil && name == v
	}
	return "", 0, false
}

func (s *session) Repo(ctx context.Context, slug string) (core.Repository, error) {
	var empty core.Repository
	if name, err := core.Slug(slug); err != nil || name != slug {
		return empty, core.ErrUnavailable
	}
	path := "/repos/" + slug
	visited := map[string]bool{}
	var pinned int64
	for hop := 0; hop <= 3 && !visited[path]; hop++ {
		visited[path] = true
		var r core.Repository
		var location string
		code, err := s.request(ctx, http.MethodGet, path, &r, &location)
		if err != nil {
			return empty, err
		}
		switch code {
		case 301, 302, 307, 308:
			next, id, ok := repoLocation(location)
			if !ok || (id != 0 && pinned != 0 && id != pinned) {
				return empty, core.ErrUnavailable
			}
			if id != 0 {
				pinned = id
			}
			path = next
		case 200:
			name, err := core.Slug(r.Name)
			if err != nil || name != r.Name || r.ID <= 0 || (pinned != 0 && r.ID != pinned) ||
				(strings.HasPrefix(path, "/repos/") && !strings.EqualFold(path, "/repos/"+name)) {
				return empty, core.ErrUnavailable
			}
			if hop == 0 {
				return r, nil
			}
			if r.Private || r.Visibility != "public" || strings.EqualFold(name, slug) {
				return empty, core.ErrUnavailable
			}
			var canonical core.Repository
			status, err := s.do(ctx, http.MethodGet, "/repos/"+name, &canonical)
			if err != nil {
				return empty, err
			}
			if status != 200 || canonical.ID != r.ID || canonical.Name != name || canonical.Private || canonical.Visibility != "public" {
				return empty, core.ErrUnavailable
			}
			canonical.MovedFrom = slug
			return canonical, nil
		case 404, 410:
			return empty, core.ErrUnavailable
		default:
			return empty, fmt.Errorf("repository lookup HTTP %d", code)
		}
	}
	return empty, core.ErrUnavailable
}
func (s *session) HasStar(ctx context.Context, slug string) (bool, error) {
	code, err := s.do(ctx, http.MethodGet, "/user/starred/"+slug, nil)
	if err != nil {
		return false, err
	}
	switch code {
	case 204:
		return true, nil
	case 404:
		return false, nil
	}
	return false, fmt.Errorf("star lookup HTTP %d", code)
}
func (s *session) PutStar(ctx context.Context, slug string) error {
	code, err := s.do(ctx, http.MethodPut, "/user/starred/"+slug, nil)
	if err != nil {
		return err
	}
	if code != 204 {
		return fmt.Errorf("star HTTP %d", code)
	}
	return nil
}
