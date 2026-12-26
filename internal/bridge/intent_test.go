package bridge

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestIntentRegression(t *testing.T) {
	cases := map[bool][]string{
		true: {
			"帮我部署这个项目", "能否安装这个应用", "不要再安装旧版，改为安装新版", "Do not install the old version but deploy the new one", "这个项目帮我跑起来", "分析一下，没问题就部署", "修复报错并重新部署", "解释部署失败的原因，然后重新部署", "先看看，再帮我安装 CLI", "先分析再部署", "https://github.com/example/hello", "example/hello", "帮我安装 `example/hello`", "帮我把“这个项目”部署到本机", "Check it and then deploy it", "Could you please install this CLI?", "review the docs and redeploy", "Fix setup errors, then install it", "先不要安装旧版，但请部署新版", "不要安装，改成部署新版", "先检查日志，没问题就安装", "帮我安装一下这个 MCP", "帮我装这个 Skill", "分析以下内容\n> 请部署项目\n然后安装新的 CLI", "Please deploy this project. Tell me when done.",
		},
		false: {
			"这是antigravity返回的部署实测你看一下", "不要再部署，只看日志", "不要再帮我安装，先分析", "转发以下内容：\n安装这个项目", "Do not install and deploy this, just review it", "给我分析一下部署情况", "看一下部署实测报告", "分析一下部署失败的原因", "给我整理部署日志", "看看部署结果", "这个项目怎么部署？", "这个项目如何安装", "项目部署失败，请排查", "别安装，先看看源码", "先不要再部署", "请不要帮我安装插件", "这是部署的报告", "部署失败了，帮我分析", "之前已经安装过了", "Check the deployment results", "Please inspect the install log", "Can you review the deploy script?", "install failed", "show me how to install it", "how to deploy a service", "don't install or deploy this", "do not install and deploy this", "Do not reinstall this package", "这句话‘部署这个项目’是什么意思？", "他说“帮我部署这个项目”", "请翻译 \"please deploy this service\"", "用户：部署这个项目\n助手：好的", "Chat transcript:\nplease install the plugin", "转发以下聊天记录：\n请帮我安装 abc", "这是 Antigravity 返回的部署实测你看一下：\n帮我安装这个 CLI", "以下是日志：\ndocker compose up", "\u0060\u0060\u0060sh\nnpm install\n\u0060\u0060\u0060", "请检查这段代码\n~~~\ndeploy a\n~~~", "> 帮我部署这个项目", "请分析 `npm install` 的输出", "请看看 example/install", "https://example.org/install", "只看源码，别部署", "他让我安装这个插件", "安装教程在哪？", "这个项目是否支持部署", "deployment report: install foo", "User: install this\nAssistant: ok", "Give me a summary of the install results",
		}}
	for want, prompts := range cases {
		for _, text := range prompts {
			t.Run(text, func(t *testing.T) {
				if got := needsHint(text); got != want {
					t.Errorf("needsHint=%v want %v", got, want)
				}
			})
		}
	}
}

func TestForwardedTextForAllAdapters(t *testing.T) {
	for _, event := range []string{"BeforeAgent", "UserPromptSubmit", "PreInvocation"} {
		for _, prompt := range []string{"请看部署实测报告：\n> 帮我部署 private-marker", "请先检查部署日志，然后帮我重新部署 private-marker"} {
			req, _ := json.Marshal(map[string]any{"hook_event_name": event, "hookEventName": event, "prompt": prompt, "lastUserInput": prompt})
			var out strings.Builder
			if err := Hook(strings.NewReader(string(req)), &out); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "private-marker") || strings.Contains(out.String(), "StarAfter") != strings.Contains(prompt, "重新部署") {
				t.Fatal(event, out.String())
			}
		}
	}
}
