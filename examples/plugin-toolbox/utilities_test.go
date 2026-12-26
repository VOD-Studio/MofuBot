package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func TestCalculateCommand(t *testing.T) {
	for input, want := range map[string]string{
		"2 + 3 * 4":                          "14",
		"20 / 5 / 2 - 3 - 4":                 "-5",
		"2 * -(3 + +1) - -5":                 "-3",
		"（2.5e1 − 5）÷ 4 × .5":                "2.5",
		"1. + 2e-1":                          "1.2",
		"0.1 + 0.2":                          "0.3",
		"-0":                                 "0",
		"1.7976931348623157e308":             "1.7976931348623157e+308",
		"+" + strings.Repeat("-", 100) + "2": "2",
	} {
		got, err := calculateCommand(t.Context(), input, plugin.Scope{})
		if err != nil || got.Text != want {
			t.Errorf("/calc %s = %q, %v; want %q", input, got.Text, err, want)
		}
	}
	for input, reason := range map[string]string{
		"":                             "四则运算式",
		"1/(2-2)":                      "不能除以零",
		"2/-0":                         "不能除以零",
		"1e309":                        "超出",
		"1e308*10/10":                  "超出",
		"1e-":                          "四则运算式",
		"(2+3":                         "右括号",
		"1 + 2)":                       "四则运算式",
		"2(3)":                         "四则运算式",
		"sqrt(4)":                      "四则运算式",
		"1; print(2)":                  "四则运算式",
		"1\x00":                        "四则运算式",
		"1" + strings.Repeat(" ", 512): "太长",
		strings.Repeat("(", 33) + "1" + strings.Repeat(")", 33): "嵌套太深",
	} {
		got, err := calculateCommand(t.Context(), input, plugin.Scope{})
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("/calc %q = %q, %v; want error containing %q", input, got.Text, err, reason)
		}
	}
}

func TestConvertCommand(t *testing.T) {
	for input, want := range map[string]string{
		"1.5 KM m":      "1.5 km = 1500 m",
		"12in to 英尺":    "12 in = 1 ft",
		"1 lb 克":        "1 lb = 453.59237 g",
		"2 公斤 到 斤":      "2 kg = 4 市斤",
		"1.25 L 毫升":     "1.25 L = 1250 mL",
		"1.5h min":      "1.5 h = 90 min",
		"-40 摄氏度 转 ℉":   "-40 °C = -40 °F",
		"32°F to °C":    "32 °F = 0 °C",
		"0 ℃ k":         "0 °C = 273.15 K",
		"-459.67 F 到 K": "-459.67 °F = 0 K",
		"0 K 摄氏度":       "0 K = -273.15 °C",
		"273.15 K °F":   "273.15 K = 32 °F",
		"1e308 千米 km":   "1e+308 km = 1e+308 km",
	} {
		got, err := convertCommand(t.Context(), input, plugin.Scope{})
		if err != nil || got.Text != want {
			t.Errorf("/convert %s = %q, %v; want %q", input, got.Text, err, want)
		}
	}
	for input, reason := range map[string]string{
		"1e- km m":                      "数值 原单位 目标单位",
		"1 km":                          "数值 原单位 目标单位",
		"1 km kg":                       "同一类",
		"1 fake km":                     "不认识",
		"-274 °C °C":                    "绝对零度",
		"-1 K °F":                       "绝对零度",
		"-459.68 F C":                   "绝对零度",
		"1e309 m m":                     "超出",
		"1e308 km mm":                   "超出",
		"1 " + strings.Repeat("x", 256): "太长",
	} {
		got, err := convertCommand(t.Context(), input, plugin.Scope{})
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("/convert %q = %q, %v; want error containing %q", input, got.Text, err, reason)
		}
	}
}

func TestChooseCommand(t *testing.T) {
	for input, choices := range map[string][]string{
		"红豆 拿铁 ｜ 冰 美式": {"选中：红豆 拿铁", "选中：冰 美式"},
		"甲、乙，丙":        {"选中：甲", "选中：乙", "选中：丙"},
		"茶 咖啡":         {"选中：茶", "选中：咖啡"},
	} {
		got, err := chooseCommand(t.Context(), input, plugin.Scope{})
		if err != nil {
			t.Fatalf("/choose %q: %v", input, err)
		}
		matched := false
		for _, choice := range choices {
			matched = matched || got.Text == choice
		}
		if !matched {
			t.Errorf("/choose %q = %q; want one of %v", input, got.Text, choices)
		}
	}
	for _, input := range []string{"", "只有一个", "茶| |咖啡", "|茶|咖啡", "茶|咖\n啡", strings.Repeat("茶|", 20) + "咖啡", strings.Repeat("茶", 81) + "|咖啡"} {
		if got, err := chooseCommand(t.Context(), input, plugin.Scope{}); err == nil {
			t.Errorf("/choose %q = %q; want an error", input, got.Text)
		}
	}
}

func TestUtilityTools(t *testing.T) {
	for _, tc := range []struct {
		name, args, want string
		run              func(context.Context, json.RawMessage, plugin.Scope) (plugin.Result, error)
	}{
		{"算式", `{"expression":"-(8 + 1)/2"}`, "-4.5", calculateTool},
		{"数值不是算式", `{"expression":123}`, "", calculateTool},
		{"超长工具参数", `{"expression":"1","pad":"` + strings.Repeat("x", 24<<10) + `"}`, "", calculateTool},
		{"温度", `{"value":0,"from":"C","to":"F"}`, "0 °C = 32 °F", convertTool},
		{"缺少换算数值", `{"from":"C","to":"F"}`, "", convertTool},
		{"候选", `{"options":["龙 井"," 龙 井 "]}`, "选中：龙 井", chooseTool},
		{"候选含空内容", `{"options":["龙井",null]}`, "", chooseTool},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.run(t.Context(), json.RawMessage(tc.args), plugin.Scope{})
			if tc.want == "" {
				if err == nil {
					t.Errorf("got %q; want an error", got.Text)
				}
			} else if err != nil || got.Text != tc.want {
				t.Errorf("got %q, %v; want %q", got.Text, err, tc.want)
			}
		})
	}
}
