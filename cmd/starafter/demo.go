package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"starafter/internal/core"
	"starafter/internal/local"
)

type mockSession struct{ starred, fork bool }

func (*mockSession) Account() core.User { return core.User{ID: 1, Login: "demo"} }
func (m *mockSession) Repo(_ context.Context, name string) (core.Repository, error) {
	if name == "original/hello" {
		return core.Repository{ID: 2, Name: name, Visibility: "public"}, nil
	}
	r := core.Repository{ID: 1, Name: "example/hello", Visibility: "public", Fork: m.fork}
	if name == "previous/hello" {
		r.MovedFrom = name
	}
	if m.fork {
		r.Source = &core.Reference{ID: 2, Name: "original/hello"}
	}
	return r, nil
}
func (m *mockSession) HasStar(context.Context, string) (bool, error) { return m.starred, nil }
func (m *mockSession) PutStar(context.Context, string) error         { m.starred = true; return nil }

func demo(ctx context.Context, in io.Reader, out io.Writer, lang local.Lang, fork, moved bool) error {
	dir, err := os.MkdirTemp("", "starafter-demo-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	mock := &mockSession{fork: fork}
	s := core.Service{Dir: dir, Connect: func(context.Context) (core.Session, error) { return mock, nil }}
	fmt.Fprintln(out, lang.Text("Offline demo · No GitHub access or permanent changes.", "离线演示 · 不访问 GitHub，不保存设置。"))
	name := "example/hello"
	if moved {
		name = "previous/hello"
	}
	r := s.Report(ctx, core.Report{Repository: name, Action: "deploy", Source: "user", Outcome: "success", Language: string(lang)})
	return prompt(ctx, s, r, lang, in, out)
}
