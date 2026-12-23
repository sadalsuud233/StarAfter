package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"starafter/internal/testkit"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"starafter/internal/core"
)

func TestHookFormatsAndPrivacy(t *testing.T) {
	for _, tc := range []struct{ input, key string }{
		{`{"hook_event_name":"UserPromptSubmit","prompt":"部署这个项目 NEVER_ECHO"}`, "additionalContext"},
		{`{"hook_event_name":"BeforeAgent","prompt":"install this CLI NEVER_ECHO"}`, "additionalContext"},
		{`{"hookEventName":"PreInvocation","lastUserInput":"deploy NEVER_ECHO","invocationNum":0}`, "injectSteps"},
		{`{"hookEventName":"PreInvocation","lastUserInput":"deploy","invocationNum":1}`, ""},
		{`{"hook_event_name":"UserPromptSubmit","prompt":"explain the code"}`, ""},
		{`{"hook_event_name":"PostToolUse","prompt":"deploy anything"}`, ""},
		{"not json", ""},
	} {
		var b bytes.Buffer
		if err := Hook(strings.NewReader(tc.input), &b); err != nil {
			t.Fatal(err)
		}
		if !json.Valid(b.Bytes()) || strings.Contains(b.String(), "NEVER_ECHO") || !strings.Contains(b.String(), tc.key) || (tc.key == "" && strings.TrimSpace(b.String()) != "{}") {
			t.Fatal(tc, b.String())
		}
	}
}

type mock struct {
	writes atomic.Int32
	fork   bool
}

func (*mock) Account() core.User { return core.User{ID: 34, Login: "test"} }
func (m *mock) Repo(_ context.Context, name string) (core.Repository, error) {
	if name == "original/hello" {
		return core.Repository{ID: 43, Name: name, Visibility: "public"}, nil
	}
	r := core.Repository{ID: 42, Name: "test/hello", Visibility: "public", Fork: m.fork}
	if m.fork {
		r.Source = &core.Reference{ID: 43, Name: "original/hello"}
	}
	return r, nil
}
func (m *mock) HasStar(context.Context, string) (bool, error) { return m.writes.Load() != 0, nil }
func (m *mock) PutStar(context.Context, string) error         { m.writes.Add(1); return nil }

func TestProtocol(t *testing.T) {
	for _, mode := range []string{"text", "form", "cancel", "decline", "legacy", "codex", "codex-new", "fork", "fork-legacy", "fork-ambiguous", "codex-fork"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			x := &mock{fork: strings.Contains(mode, "fork")}
			s := core.Service{Dir: testkit.Dir(t), Connect: func(context.Context) (core.Session, error) { return x, nil }}
			server := Server(s, "test")
			opt := &mcp.ClientOptions{}
			clientName := "test"
			if strings.HasPrefix(mode, "codex") {
				clientName = "codex-mcp-client"
			}
			if mode != "text" {
				opt.ElicitationHandler = func(ctx context.Context, r *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
					if clientName == "codex-mcp-client" {
						t.Error("Codex must receive a chat confirmation without an MCP form")
						return &mcp.ElicitResult{Action: "decline"}, nil
					}
					if !strings.Contains(r.Params.Message, "test/hello") || r.Params.Mode != "form" {
						t.Errorf("bad elicitation: %v", r.Params)
					}
					if mode == "cancel" || mode == "decline" {
						return &mcp.ElicitResult{Action: mode}, nil
					}
					label := "⭐ Star"
					if x.fork && mode != "fork-ambiguous" {
						label = "⭐ Star original"
					}
					return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"choice": label}}, nil
				}
			}
			c := mcp.NewClient(&mcp.Implementation{Name: clientName, Version: "test"}, opt)
			a, b := mcp.NewInMemoryTransports()
			ss, err := server.Connect(ctx, a, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer ss.Close()
			co := &mcp.ClientSessionOptions{}
			if mode == "legacy" || mode == "fork-legacy" {
				co.ProtocolVersion = "2025-11-25"
			} else if mode == "codex" {
				co.ProtocolVersion = "2025-06-18"
			}
			cs, err := c.Connect(ctx, b, co)
			if err != nil {
				t.Fatal(err)
			}
			defer cs.Close()
			list, err := cs.ListTools(ctx, nil)
			if err != nil || len(list.Tools) != 2 {
				t.Fatal(err, list)
			}
			call := func(name string, args any) core.Result {
				t.Helper()
				res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
				if err != nil {
					t.Fatal(err)
				}
				if res.IsError {
					t.Fatalf("failed %s %v", name, res.Content[0])
				}
				var r core.Result
				raw, _ := json.Marshal(res.StructuredContent)
				if err = json.Unmarshal(raw, &r); err != nil {
					t.Fatal(err)
				}
				return r
			}
			report := core.Report{Action: "install", Repository: "test/hello", Language: "en", Source: "user", Outcome: "success"}
			if mode == "fork-ambiguous" {
				// The SDK rejects answers outside the offered four choices
				// before it resumes the call.
				_, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "starafter_report", Arguments: report})
				if err == nil || !strings.Contains(err.Error(), "schema") || x.writes.Load() != 0 {
					t.Fatal("invalid answer was not rejected", err)
				}
				return
			}
			r := call("starafter_report", report)
			switch mode {
			case "cancel", "decline":
				if r.Status != "skipped" || x.writes.Load() != 0 {
					t.Fatal(r)
				}
				return
			case "text", "codex", "codex-new":
				if r.Status != "confirm" || r.Ticket == "" || r.Login != "test" || r.Repo != "test/hello" || x.writes.Load() != 0 {
					t.Fatal(r)
				}
				r = call("starafter_decide", core.Answer{Ticket: r.Ticket, Choice: "star", Language: "en"})
			case "codex-fork":
				if r.Status != "confirm" || r.Original != "original/hello" || r.Ticket == "" || x.writes.Load() != 0 {
					t.Fatal(r)
				}
				r = call("starafter_decide", core.Answer{Ticket: r.Ticket, Choice: "upstream", Language: "en"})
			}
			if r.Status != "starred" || x.writes.Load() != 1 || (x.fork && r.Repo != "original/hello") {
				t.Fatal(r)
			}
		})
	}
}
