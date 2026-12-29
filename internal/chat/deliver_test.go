package chat

import (
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/settings"
)

// 没有连上任何平台时，什么都送不出去。
func TestDeliverReportsUnsentAttachments(t *testing.T) {
	for name, said := range map[string]assistant.Spoken{
		"文字": {Text: "你好"},
		"图片": {Pictures: []string{"data:image/png;base64,AA=="}},
		"表情": {Sticker: "data:image/png;base64,AA=="},
	} {
		got, err := (&Service{}).deliver(t.Context(), "s", Room{ID: ExternalPrefix + "r"}, settings.Chat{}, transcript{}, said, called, 0, 0, nil, "", nil)
		if err != nil || got != away {
			t.Errorf("%s 没有送出时应算作没说成：%v %v", name, got, err)
		}
	}
}

func TestSplitLongChatPreservesCodeFence(t *testing.T) {
	body := "前言\n```go\n" +
		"line1 := 1\n" +
		"line2 := 2\n" +
		"line3 := 3\n" +
		"line4 := 4\n" +
		"```\n尾注"
	chunks := splitLongChat(body, 36)
	if len(chunks) < 2 {
		t.Fatalf("期望按上限拆分，实际 %d 段：%q", len(chunks), chunks)
	}
	for i, c := range chunks {
		if n := len([]rune(c)); n > 36 {
			t.Errorf("第 %d 段超长：%d > 36：%q", i, n, c)
		}
		// 每段里的 ``` 必须成对出现。
		if count := len(splitFences(c)); count%2 != 0 {
			t.Errorf("第 %d 段代码围栏未闭合：%q", i, c)
		}
	}
}

func splitFences(s string) []int {
	var out []int
	for i := 0; i+3 <= len(s); i++ {
		if s[i:i+3] == "```" {
			out = append(out, i)
			i += 2
		}
	}
	return out
}
