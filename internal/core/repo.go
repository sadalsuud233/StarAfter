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
	if prefix, path, ok := strings.Cut(input, ":"); ok && strings.EqualFold(prefix, "git@github.com") {
		if strings.ContainsAny(path, ":?#") {
			return "", ErrRepo
		}
		input = path
	} else if host, _, ok := strings.Cut(input, "/"); ok && githubHost(host) {
		input = "https://" + input
	}
	if strings.Contains(input, "://") {
		u, err := url.Parse(input)
		if err != nil || !githubHost(u.Host) {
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
		// Validate the ASCII owner and repo before decoding. Escapes in file
		// names after a recognized route (including Unicode) don't change them.
		input = strings.TrimPrefix(u.EscapedPath(), "/")
		p := strings.SplitN(input, "/", 4)
		if len(p) > 2 {
			switch p[2] {
			case "tree", "blob", "releases", "archive", "commit", "commits", "issues", "pull", "pulls", "wiki", "actions", "discussions", "tags":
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

func githubHost(host string) bool {
	return strings.EqualFold(host, "github.com") || strings.EqualFold(host, "www.github.com")
}

func officialURL(s string) bool {
	u, err := url.Parse(strings.TrimSpace(s))
	return err == nil && u.Scheme == "https" && githubHost(u.Host) && u.User == nil
}
