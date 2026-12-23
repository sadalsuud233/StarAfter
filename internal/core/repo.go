// Package core implements the approval and repository policy for every entry point.
package core

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var ownerRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}$`)
var repoRE = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,100}$`)

var ErrRepo = errors.New("expected a github.com repository URL or owner/repo")

// Slug only accepts github.com, never arbitrary URLs or shell fragments.
// Full web links may refer to a file, release or subdirectory in the repo.
func Slug(input string) (string, error) {
	input = strings.TrimSpace(input)
	if strings.HasPrefix(input, "git@github.com:") {
		input = strings.TrimPrefix(input, "git@github.com:")
	}
	if strings.HasPrefix(input, "github.com/") {
		input = "https://" + input
	}
	if strings.Contains(input, "://") {
		u, err := url.Parse(input)
		if err != nil || !strings.EqualFold(u.Host, "github.com") || u.RawPath != "" {
			return "", ErrRepo
		}
		switch u.Scheme {
		case "https", "git+https":
			if u.User != nil {
				return "", ErrRepo
			}
		case "ssh", "git+ssh":
			if u.User.String() != "git" {
				return "", ErrRepo
			}
		default:
			return "", ErrRepo
		}
		input = strings.TrimPrefix(u.Path, "/")
		p := strings.SplitN(input, "/", 4)
		if len(p) > 2 {
			switch p[2] {
			case "tree", "blob", "releases", "archive", "commit", "issues", "pull", "wiki", "actions", "discussions", "tags":
			case "":
				if len(p) > 3 {
					return "", ErrRepo
				}
			default:
				return "", ErrRepo
			}
			input = p[0] + "/" + p[1]
		}
	}
	owner, repo, ok := strings.Cut(strings.TrimSuffix(input, "/"), "/")
	repo = strings.TrimSuffix(repo, ".git")
	if !ok || !ownerRE.MatchString(owner) || strings.HasSuffix(owner, "-") || !repoRE.MatchString(repo) || repo == "." || repo == ".." {
		return "", ErrRepo
	}
	return owner + "/" + repo, nil
}
