package bridge

import (
	"encoding/json"
	"io"
	"regexp"
	"strings"

	"starafter/internal/core"
)

// Hooks are stateless hints. They never invoke GitHub, infer approval from
// natural language, save prompts, or treat a command exit as success.
var (
	deployment = regexp.MustCompile(`(?i)\b(deploy(ing)?|install(ing)?|set\s*up|self-host|spin up|bring up|provision|roll out|docker[- ]compose\s+up)\b|安装|部署|搭建|接入|帮我装|给我装|(^|[\s请把，。])装(一下|上|个|这|这个)|配(置)?一下|跑起来|拉起来|启动这个项目|上线`)
	readOnly   = regexp.MustCompile(`(?i)^(请|帮我|麻烦|先|只|请先|只需)*(解释|讲解|讲讲|分析|看看|阅读|审查|评审|总结|介绍|如何|怎么|教我|查看|了解|检查|研究|对比|翻译|封装|组装)|^(please\s+)?(explain|review|analy[sz]e|describe|read|how|what|why|summarize|show me how)\b`)
	negative   = regexp.MustCompile(`(?i)(不要|别|不用|无需|禁止|不需要|暂不|不想)(再|直接|帮我|给我)?(安?装|部署|搭建|配置|接入|启动|上线)|\b(do not|don['’]t|never|without|no)\s+(actually\s+)?(install(ing)?|deploy(ing)?|set\s*up)\b`)
	clauses    = regexp.MustCompile(`[，,。；;！!？?\n]|然后|再帮我|(?i)\band then\b`)
	link       = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]*://|git@github\.com:|(?:www\.)?github\.com/)[^\s，。；！？]*`)
)

// A standalone reference is only a hint to check the conversation for intent.
// Do not pass the reference or the prompt through to the agent.
func needsHint(prompt string) bool {
	p := strings.TrimSpace(prompt)
	if _, err := core.Slug(p); err == nil && !strings.ContainsAny(p, " \r\n\t") {
		return true
	}
	// A URL path or query can contain "install" without an install request.
	for _, clause := range clauses.Split(link.ReplaceAllString(p, " "), -1) {
		c := strings.TrimSpace(clause)
		if deployment.MatchString(c) && !readOnly.MatchString(c) && !negative.MatchString(c) {
			return true
		}
	}
	return false
}

func Hook(in io.Reader, out io.Writer) error {
	var event struct {
		Name       string `json:"hook_event_name"`
		Prompt     string `json:"prompt"`
		AGName     string `json:"hookEventName"`
		AGPrompt   string `json:"lastUserInput"`
		Invocation int    `json:"invocationNum"`
	}
	body := map[string]any{}
	if json.NewDecoder(io.LimitReader(in, 1<<20)).Decode(&event) == nil {
		reminder := "Check conversation context first. A link alone is not a request to install or star. Use the starafter skill only for a human-requested deployment or install. " + instructions
		switch {
		case (event.Name == "UserPromptSubmit" || event.Name == "BeforeAgent") && needsHint(event.Prompt):
			body["hookSpecificOutput"] = map[string]string{"hookEventName": event.Name, "additionalContext": reminder}
		case event.AGName == "PreInvocation" && event.Invocation == 0 && needsHint(event.AGPrompt):
			body["injectSteps"] = []any{map[string]any{"systemMessage": map[string]string{"systemMessage": reminder}}}
		}
	}
	return json.NewEncoder(out).Encode(body)
}
