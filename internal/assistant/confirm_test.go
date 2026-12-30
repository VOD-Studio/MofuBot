package assistant

import (
	"strings"
	"testing"
)

func TestHelpGroupedAndCollapsible(t *testing.T) {
	cmds := []Command{
		{Name: "quiet", Description: "让我安静一会儿", Mention: true},
		{Name: "wake", Description: "让我提前回来", Mention: true},
		{Name: "forget", Description: "忘掉你的事", Mention: true},
		{Name: "remember", Description: "重新记得你"},
		{Name: "help", Description: "查看可用的命令", Mention: true},
		{Name: "issue", Description: "整理成 GitHub issue", Source: "GitHub"},
		{Name: "docs", Description: "查仓库文档", Source: "GitHub"},
		{Name: "download", Description: "查看最新下载链接", Source: CustomCommandSource},
	}
	plain := Help(cmds)
	if strings.Contains(plain, "`/") {
		t.Fatalf("帮助文本不应带有多余的反引号：\n%s", plain)
	}
	iBase := strings.Index(plain, "**基础命令**")
	iCustom := strings.Index(plain, "**自定义指令**")
	iGitHub := strings.Index(plain, "**GitHub**")
	if iBase < 0 || iCustom <= iBase || iGitHub <= iCustom {
		t.Fatalf("帮助分组顺序不对：\n%s", plain)
	}
	if strings.Contains(plain, ">> ") {
		t.Fatalf("普通 Help 不应输出折叠引用前缀：\n%s", plain)
	}
	if strings.Contains(plain, "（GitHub）") {
		t.Fatalf("按来源分组后不应每行重复来源：\n%s", plain)
	}

	reply := HelpReply(cmds)
	if !reply.Rich || !reply.NoPreview {
		t.Fatalf("HelpReply 应启用富文本并关闭预览：%+v", reply)
	}
	if !strings.Contains(reply.Text, ">> /quiet · @ 我，让我安静一会儿") {
		t.Fatalf("5 条以上的分组应使用可折叠引用块：\n%s", reply.Text)
	}
	if !strings.Contains(reply.Text, "\n> /download · 查看最新下载链接") || !strings.Contains(reply.Text, "\n> /issue · 整理成 GitHub issue") {
		t.Fatalf("短分组应使用普通引用块：\n%s", reply.Text)
	}
}

func TestFormatButtonsMarkdown(t *testing.T) {
	got := FormatButtonsMarkdown("下载说明", [][]ReplyButton{
		{{Text: "正式版", URL: "https://example.com/stable"}, {Text: "测试版", URL: "https://example.com/beta"}},
	})
	want := "下载说明\n\n- [正式版](https://example.com/stable)\n- [测试版](https://example.com/beta)"
	if got != want {
		t.Fatalf("按钮降级文本不符：\n%q\n%q", got, want)
	}
}
