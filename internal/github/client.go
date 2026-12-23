// Package github talks only to GitHub's public API and device endpoints.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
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
	req, err := http.NewRequestWithContext(ctx, method, api+path, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("User-Agent", "StarAfter")
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	res, err := s.http.Do(req)
	if err != nil {
		return 0, errors.New("GitHub connection failed")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return 0, core.ErrLogin
	}
	if res.StatusCode == http.StatusOK && out != nil {
		err = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(out)
	}
	return res.StatusCode, err
}

func (s *session) Repo(ctx context.Context, slug string) (core.Repository, error) {
	var r core.Repository
	code, err := s.do(ctx, http.MethodGet, "/repos/"+slug, &r)
	if err != nil {
		return r, err
	}
	switch code {
	case 200:
		return r, nil
	case 301, 302, 307, 308, 404, 410:
		return r, core.ErrUnavailable
	}
	return r, fmt.Errorf("repository lookup HTTP %d", code)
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
