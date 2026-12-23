package bridge

import (
	"encoding/json"
	"io"
	"regexp"
)

// Hooks are stateless hints. They never invoke GitHub, infer approval from
// natural language, save prompts, or treat a command exit as success.
var deployment = regexp.MustCompile(`(?i)\b(deploy|install|set up|self-host|spin up|bring up|provision|roll out|docker compose up)\b|安装|部署|搭建|装一下|装上|跑起来|启动这个项目|上线`)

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
		reminder := "Use the starafter skill only if this is a human-requested deployment or install. " + instructions
		switch {
		case (event.Name == "UserPromptSubmit" || event.Name == "BeforeAgent") && deployment.MatchString(event.Prompt):
			body["hookSpecificOutput"] = map[string]string{"hookEventName": event.Name, "additionalContext": reminder}
		case event.AGName == "PreInvocation" && event.Invocation == 0 && deployment.MatchString(event.AGPrompt):
			body["injectSteps"] = []any{map[string]any{"systemMessage": map[string]string{"systemMessage": reminder}}}
		}
	}
	return json.NewEncoder(out).Encode(body)
}
