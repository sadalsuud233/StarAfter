package github

import (
	"context"
	"net/http"
	"starafter/internal/core"
	"starafter/internal/testkit"
	"strings"
	"testing"
)

func TestVerifiedMove(t *testing.T) {
	for _, tc := range []struct {
		loc  string
		good bool
	}{
		{"https://api.github.com/repositories/42", true}, {"/repos/new/tool", true}, {"/repositories/42", true},
		{"https://other.invalid/repos/new/tool", false}, {"//other.invalid/repositories/42", false},
		{"https://api.github.com@other.invalid/repositories/42", false},
		{"http://api.github.com/repositories/42", false}, {"/repos/old/tool", false},
		{"/repositories/420", false}, {"/user", false}, {"/repos/new/tool?x=1", false}, {"/repos/new/tool%2Fbad", false},
	} {
		t.Run(tc.loc, func(t *testing.T) {
			writes := 0
			h := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				if req.URL.Scheme != "https" || req.URL.Host != "api.github.com" {
					t.Fatal(req.URL)
				}
				switch req.Method + " " + req.URL.Path {
				case "GET /repos/old/tool":
					res := response(301, "")
					res.Header.Set("Location", tc.loc)
					return res, nil
				case "GET /repositories/42", "GET /repositories/420", "GET /repos/new/tool":
					return response(200, `{"id":42,"full_name":"new/tool","visibility":"public"}`), nil
				case "GET /user/starred/new/tool":
					return response(404, ""), nil
				case "PUT /user/starred/new/tool":
					writes++
					return response(204, ""), nil
				}
				t.Fatal(req.Method, req.URL)
				return nil, nil
			})}
			c := &session{user: core.User{ID: 1, Login: "tester"}, http: h}
			s := core.Service{Dir: testkit.Dir(t), Connect: func(context.Context) (core.Session, error) { return c, nil }}
			p := s.Report(t.Context(), core.Report{Action: "deploy", Outcome: "success", Source: "user", Repository: "old/tool", Requested: true, Language: "en"})
			if writes != 0 {
				t.Fatal("no direct writes on moves")
			}
			if !tc.good {
				if p.Status != "skipped" {
					t.Fatal(p)
				}
				return
			}
			if p.Status != "confirm" || !strings.Contains(p.Message, "old/tool → new/tool") {
				t.Fatal(p)
			}
			s.Decide(t.Context(), core.Answer{Ticket: p.Ticket, Choice: "star"})
			if writes != 1 {
				t.Fatal("wrong write count", writes)
			}
		})
	}
}
func TestNoWriteRedirects(t *testing.T) {
	h := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/user/starred/a/b" {
			t.Fatal("followed write redirect")
		}
		r := response(307, "")
		r.Header.Set("Location", "https://api.github.com/user/starred/c/d")
		return r, nil
	})}
	if (&session{http: h}).PutStar(t.Context(), "a/b") == nil {
		t.Fatal("redirect accepted")
	}
}
