package bridge

import (
	"starafter/internal/core"
	"starafter/internal/local"
	"strings"
	"testing"
)

func TestPromptHints(t *testing.T) {
	for _, p := range []string{"https://example.org/install", "看下 https://github.com/a/install", "see github.com/org/repo?task=deploy"} {
		if needsHint(p) {
			t.Error("URL interpreted as an instruction", p)
		}
	}
	if !needsHint("https://github.com/a/b，帮我安装") {
		t.Error("ignored the installation request after a URL")
	}
	for _, p := range []string{"帮我装这个 CLI", "帮我装个 MCP", "给我配一下这个 MCP", "把这个项目跑起来", "setup this project", "docker-compose up", "git@GitHub.com:a/b.git", "https://www.github.com/a/b/issues/3", "owner/repo", "先看看文档，然后帮我安装它", "please install this plugin"} {
		if !needsHint(p) {
			t.Error("missed", p)
		}
	}
	for _, p := range []string{"帮我封装这个函数", "帮我封装一个装饰器", "分析一下这个项目的安装流程", "先别安装，看看代码有没有问题", "帮我解释一下 setup.py", "只看看代码，别安装", "explain setup.py", "don't install this", "how do I deploy this?", "https://github.com.invalid/a/b", "read this owner/repo", "./a/b"} {
		if needsHint(p) {
			t.Error("unnecessary hint", p)
		}
	}
}
func TestForkForm(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		q := form(core.Result{Original: "test/root", Message: "test/root or test/fork"}, lang)
		choices := q.RequestedSchema.(map[string]any)["properties"].(map[string]any)["choice"].(map[string]any)["enum"].([]string)
		if len(choices) != 4 || choices[0] != options(local.Language(lang), false)[0] || !strings.Contains(choices[2], "⭐") {
			t.Fatal(choices)
		}
	}
}
