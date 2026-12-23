package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"starafter/internal/core"
	"starafter/internal/local"
)

type mockSession struct{ starred bool }

func (*mockSession) Account() core.User { return core.User{ID: 1, Login: "demo"} }
func (*mockSession) Repo(context.Context, string) (core.Repository, error) {
	return core.Repository{ID: 1, Name: "example/hello", Visibility: "public"}, nil
}
func (m *mockSession) HasStar(context.Context, string) (bool, error) { return m.starred, nil }
func (m *mockSession) PutStar(context.Context, string) error         { m.starred = true; return nil }

func demo(ctx context.Context, in io.Reader, out io.Writer, lang local.Lang) error {
	dir, err := os.MkdirTemp("", "starafter-demo-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	mock := &mockSession{}
	s := core.Service{Dir: dir, Connect: func(context.Context) (core.Session, error) { return mock, nil }}
	fmt.Fprintln(out, lang.Text("Offline demo · No GitHub access or permanent changes.", "离线演示 · 不访问 GitHub，不保存设置。"))
	r := s.Report(ctx, core.Report{Repository: "example/hello", Action: "deploy", Source: "user", Outcome: "success", Language: string(lang)})
	return prompt(ctx, s, r, lang, in, out)
}
