package connect

import (
	"errors"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
)

func TestPrepareCommandsAndRows(t *testing.T) {
	list, err := prepareCommands([]CustomCommand{
		{
			Audience:    assistant.Audience{Access: assistant.AccessAll, Rooms: []string{assistant.AnyRoom}},
			Enabled:     true,
			Name:        "/Download",
			Description: "  查看最新   下载链接 ",
			Reply:       "**下载渠道**\n> 点击下方按钮",
			Buttons: []CommandButton{
				{Text: "正式版", URL: "https://example.com/stable"},
				{Text: "测试版", URL: "https://example.com/beta"},
				{Text: "这是一个比较长的全宽按钮说明文字", URL: "https://example.com/mirror"},
				{Text: "", URL: ""},
			},
			NoPreview: true,
		},
	})
	if err != nil {
		t.Fatalf("合法指令校验失败：%v", err)
	}
	if len(list) != 1 || list[0].Name != "download" || list[0].Description != "查看最新 下载链接" || len(list[0].Buttons) != 3 {
		t.Fatalf("规范化结果不对：%+v", list)
	}
	rows := commandButtonRows(list[0].Buttons)
	if len(rows) != 2 || len(rows[0]) != 2 || len(rows[1]) != 1 {
		t.Fatalf("按钮分行逻辑不对：%+v", rows)
	}

	invalid := []CustomCommand{
		{Audience: assistant.Audience{Access: assistant.AccessAll}, Name: "help", Description: "d", Reply: "r"},
		{Audience: assistant.Audience{Access: assistant.AccessAll}, Name: "1bad", Description: "d", Reply: "r"},
		{Audience: assistant.Audience{Access: assistant.AccessAll}, Name: "dl", Description: "", Reply: "r"},
		{Audience: assistant.Audience{Access: assistant.AccessAll}, Name: "dl", Description: "d", Reply: ""},
		{Audience: assistant.Audience{Access: assistant.AccessAll}, Name: "dl", Description: "d", Reply: "r", Buttons: []CommandButton{{Text: "坏链接", URL: "javascript:alert(1)"}}},
	}
	for _, tc := range invalid {
		if _, err := prepareCommands([]CustomCommand{tc}); !errors.Is(err, ErrInvalid) {
			t.Errorf("应拒绝非法指令 %+v，实际 err=%v", tc, err)
		}
	}
	dup := CustomCommand{Audience: assistant.Audience{Access: assistant.AccessAll}, Name: "dl", Description: "d", Reply: "r"}
	if _, err := prepareCommands([]CustomCommand{dup, dup}); !errors.Is(err, ErrInvalid) {
		t.Errorf("应拒绝重复指令名，实际 err=%v", err)
	}
}
