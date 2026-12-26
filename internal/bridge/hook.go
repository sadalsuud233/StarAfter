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
	deployment  = regexp.MustCompile(`(?i)\b((?:re-?)?deploy(ing)?|(?:re-?)?install(ing)?|set\s*up|self-host|spin up|bring up|provision|roll out|docker[- ]compose\s+up)\b|安装|部署|搭建|接入|帮我装|给我装|(^|[\s请把，。])装(一下|上|个|这|这个)|配(置)?一下|跑起来|拉起来|启动这个项目|上线`)
	readOnly    = regexp.MustCompile(`(?i)^(请|帮我|给我|你|能否|麻烦|先|只|请先|只需|可以|能不能|能|想|我想|来|再|\s)*(解释|讲解|讲讲|分析|看一?下|看[看下]|阅读|审查|评审|总结|介绍|如何|怎么|教我|查看|了解|检查|研究|对比|翻译|写一?份|生成|整理|转发|封装|组装)|^(?:(?:can|could|would|will) you\s+)?(?:please\s+)?(explain|review|analy[sz]e|describe|read|how|what|why|summari[sz]e|show me|check|inspect|debug|diagnose|compare|translate|tell me|write|did|is|has)\b`)
	description = regexp.MustCompile(`(?i)(?:安装|部署|接入|搭建|上线)(?:的|后|前|\s)*(报告|实测|情况|结果|教程|流程|文档|步骤|方案|记录|进度|状态|总结|日志|说明|指南|脚本|命令|问题|报错|失败|成功|完成|错误|方法|需求|耗时|过程|测试|时|过|了|好后)|(?:怎么|怎样|如何|为什么|是否|需要|适合|确认)(?:才能|可以|已经|支持|成功|已|要)?(?:安装|部署|接入|搭建|上线)|(?:让你|要求你)?(?:帮我)?(?:安装|部署)(?:了|过)吗|(?:仓库|项目|它)(?:需要|支持)(?:安装|部署)|(?:让我|让你|叫我|叫你|提示我|他说|原话|引用|返回的).*(?:部署|安装)|\b(?:deploy|install|setup|set up)\s+(?:reports?|results?|logs?|status|instructions?|guides?|scripts?|commands?|issues?|errors?|fail(?:ed|ure)|notes?|steps?|tutorials?|tests?|summary|output|history)\b|\b(?:how to|why|whether|tried to|asked (?:you|me) to|said to|failed to|unable to)\s+(?:re-?)?(?:deploy|install|set\s*up)\b`)
	negative    = regexp.MustCompile(`(?i)(不要|别|不用|无需|禁止|不需要|暂不|不想|不允许|不能|不必|先不|暂停|取消|停止|放弃|不再|不准|避免|暂缓|跳过|仅模拟|不做|不执行)(.{0,16})(安?装|部署|搭建|配置|接入|启动|上线|跑起来|拉起来)|\b(do not|don['’]t|never|without|no|skip|cancel|stop|avoid|must not|should not|not)\b.{0,40}\b(?:re-?)?(install|deploy|set\s*up|spin up|roll out)\w*\b`)
	sentences   = regexp.MustCompile(`(?i)[，,。；;！!？?\n]|[.]\s+|但是?|不过|改为|改成|\b(?:but|instead)\b`)
	clauses     = regexp.MustCompile(`(?i)然后|再帮我|接着|(?:并且?|顺便|再)(?:帮我|给我)?(?:重新)?(?:把|将)?|(?:没问题|通过|成功|可行|正常)(?:的话)?就|\b(?:and then|then|and|but|after that)\b`)
	link        = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]*://|git@github\.com:|(?:www\.)?github\.com/)[^\s，。；！？]*|\b[a-z0-9-]+/[a-z0-9_.-]+\b`)
	// Remove quoted requests, including short inline code. Keep the surrounding
	// verb so "install <quoted package>" remains an installation request.
	quoted     = regexp.MustCompile("(?s)`[^`]*`|“[^”]*”|‘[^’]*’|「[^」]*」|『[^』]*』|«[^»]*»|\"[^\"]*\"|(?:^|\\s)'[^'\\n]+'")
	speaker    = regexp.MustCompile(`(?i)^(?:[-*]\s*)?(?:用户|助手|系统|原文|同事|客服|user|assistant|agent|system|bot|codex|gemini|antigravity|dsh|AI)\s*[:：]`)
	transcript = regexp.MustCompile(`(?i)(?:聊天记录|对话记录|转发内容|以下是.{0,15}(?:记录|报告|日志|回复)|返回的.{0,15}(?:报告|实测|结果)|转发.{0,12}内容|forwarded message|chat (?:log|transcript)|deployment report|quoted text).{0,18}[:：]`)
)

func requestText(s string) string {
	var b strings.Builder
	fence := ""
	for line := range strings.SplitSeq(s, "\n") {
		t := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
			continue
		}
		if strings.HasPrefix(t, ">") || speaker.MatchString(t) {
			continue
		}
		if loc := transcript.FindStringIndex(t); loc != nil {
			b.WriteString(t[:loc[0]])
			break
		}
		b.WriteString(t)
		b.WriteByte('\n')
	}
	return quoted.ReplaceAllString(b.String(), " ")
}

// A standalone reference invites a context check. It is never approval.
func needsHint(prompt string) bool {
	p := strings.TrimSpace(prompt)
	if _, err := core.Slug(p); err == nil && !strings.ContainsAny(p, " \r\n\t") {
		return true
	}
	text := link.ReplaceAllString(requestText(p), " ")
	for _, line := range sentences.Split(text, -1) {
		if !deployment.MatchString(line) {
			continue
		}
		// Keep negation scoped over joined objects, e.g. "don't install or deploy".
		if negative.MatchString(line) {
			continue
		}
		for _, clause := range clauses.Split(line, -1) {
			c := strings.TrimSpace(clause)
			if deployment.MatchString(c) && !negative.MatchString(c) && !readOnly.MatchString(c) && !description.MatchString(c) {
				return true
			}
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
