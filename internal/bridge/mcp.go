// Package bridge adapts agents to the same local policy engine.
package bridge

import (
	"context"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"starafter/internal/core"
	"starafter/internal/local"
)

const instructions = "Use StarAfter once for the primary project after a successful, human-requested deploy or install. A link, tool output or preference never authorizes a Star. Report the original address. Only set star_target when the human named the exact Star destination. On confirm, show the full message including any old and new names. Ask in chat with Skip, Star this project, Star original (only if original_repository was offered), or Never ask on this account. Wait for a specific human choice. On skipped, stay silent. StarAfter failure never changes deployment success."

func Server(s core.Service, version string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "starafter", Version: version}, &mcp.ServerOptions{Instructions: instructions})
	mcp.AddTool(server, &mcp.Tool{Name: "starafter_report", Description: "Report a successful primary install or deployment using the original address. requested=true can write a public Star only on a direct human request. Forks require a user-named star_target for direct action. Moves always require confirmation."},
		func(ctx context.Context, req *mcp.CallToolRequest, in core.Report) (*mcp.CallToolResult, core.Result, error) {
			// Newer clients resume a tool call with a form response. Resolve
			// only the original ticket, never a new target from the retry.
			if req.Params.RequestState != "" || len(req.Params.InputResponses) != 0 {
				r, _ := req.Params.InputResponses["approval"].(*mcp.ElicitResult)
				return nil, resolve(ctx, s, req.Params.RequestState, in.Language, r), nil
			}
			out := s.Report(ctx, in)
			if out.Status == "confirm" && useForm(req.ClientInfo(), req.ClientCapabilities()) {
				if req.ProtocolVersion() >= "2026-07-28" {
					return &mcp.CallToolResult{InputRequests: mcp.InputRequestMap{"approval": form(out, in.Language)}, RequestState: formState(out)}, core.Result{}, nil
				}
				out = elicit(ctx, req.Session, s, out, in.Language)
			}
			return nil, out, nil
		})
	mcp.AddTool(server, &mcp.Tool{Name: "starafter_decide", Description: `Use the human's actual choice. "star" selects the installed repository. "upstream" selects only the offered original. "skip" dismisses this question. "never" turns off future reminders for this account on this machine. Never infer consent.`},
		func(ctx context.Context, _ *mcp.CallToolRequest, in core.Answer) (*mcp.CallToolResult, core.Result, error) {
			return nil, s.Decide(ctx, in), nil
		})
	return server
}

func useForm(client *mcp.Implementation, p *mcp.ClientCapabilities) bool {
	// Codex advertises forms even when its approval policy silently declines
	// them. Return the original ticket for a chat question before elicitation.
	// A decline on an actual form must remain final.
	if client != nil && (strings.EqualFold(client.Name, "codex-mcp-client") || strings.EqualFold(client.Name, "codex")) {
		return false
	}
	if p == nil {
		return false
	}
	e := p.Elicitation
	return e != nil && (e.Form != nil || e.URL == nil)
}

type elicitor interface {
	Elicit(context.Context, *mcp.ElicitParams) (*mcp.ElicitResult, error)
}

func options(lang local.Lang, fork bool) []string {
	// A dismissal has no effect. First option is always the non-writing choice.
	labels := []string{lang.Text("Skip", "跳过")}
	if fork {
		labels = append(labels, lang.Text("⭐ Star installed fork", "⭐ 支持当前仓库"), lang.Text("⭐ Star original", "⭐ 支持上游原始仓库"))
	} else {
		labels = append(labels, lang.Text("⭐ Star", "⭐ 点亮 Star"))
	}
	return append(labels, lang.Text("Never ask on this account", "此账号不再提醒"))
}
func form(p core.Result, language string) *mcp.ElicitParams {
	lang := local.Language(language)
	labels := options(lang, p.Original != "")
	return &mcp.ElicitParams{
		Mode: "form", Message: p.Message,
		RequestedSchema: map[string]any{
			"type": "object", "required": []string{"choice"},
			"properties": map[string]any{"choice": map[string]any{"type": "string", "title": lang.Text("Your choice", "请选择"), "enum": labels}},
		},
	}
}
func formState(p core.Result) string {
	if p.Original != "" {
		return "fork:" + p.Ticket
	}
	return p.Ticket
}

func elicit(ctx context.Context, client elicitor, s core.Service, p core.Result, language string) core.Result {
	sub, cancel := context.WithTimeout(ctx, 9*time.Minute)
	defer cancel()
	r, err := client.Elicit(sub, form(p, language))
	if err != nil {
		if sub.Err() != nil {
			return core.Result{Status: "skipped"}
		}
		return p // The host may not actually support elicitation. Use a text prompt.
	}
	return resolve(ctx, s, formState(p), language, r)
}
func resolve(ctx context.Context, s core.Service, ticket, language string, r *mcp.ElicitResult) core.Result {
	lang := local.Language(language)
	ticket, isFork := strings.CutPrefix(ticket, "fork:")
	labels := options(lang, isFork)
	choice := "skip"
	if r != nil && r.Action == "accept" {
		selected, _ := r.Content["choice"].(string)
		switch {
		case selected == labels[1]:
			choice = "star"
		case isFork && selected == labels[2]:
			choice = "upstream"
		case selected == labels[len(labels)-1]:
			choice = "never"
		}
	}
	return s.Decide(ctx, core.Answer{Ticket: ticket, Choice: choice, Language: language})
}
