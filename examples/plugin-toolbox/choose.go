package main

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

var choiceSeparators = strings.NewReplacer("｜", "|", ",", "|", "，", "|", "、", "|")

func chooseCommand(_ context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
	if len(args) > 8<<10 {
		return plugin.Result{}, errors.New("候选内容太长了")
	}
	if strings.ContainsAny(args, "|｜,，、") {
		return choose(strings.SplitN(choiceSeparators.Replace(args), "|", 21))
	}
	return choose(strings.Fields(args))
}

func chooseTool(_ context.Context, raw json.RawMessage, _ plugin.Scope) (plugin.Result, error) {
	var input struct{ Options []string }
	if err := decodeToolArguments(raw, &input); err != nil {
		return plugin.Result{}, err
	}
	return choose(input.Options)
}

func choose(options []string) (plugin.Result, error) {
	if len(options) < 2 || len(options) > 20 {
		return plugin.Result{}, errors.New("请给出 2 到 20 个候选，例如 /choose 茶 | 咖啡")
	}
	for i, option := range options {
		option = strings.TrimSpace(option)
		if option == "" || utf8.RuneCountInString(option) > 80 || strings.ContainsFunc(option, unicode.IsControl) {
			return plugin.Result{}, errors.New("每个候选须有 1 到 80 个字符，且不能包含控制字符")
		}
		options[i] = option
	}
	chosen := options[rand.IntN(len(options))] // #nosec G404 -- 游戏用途
	return plugin.Result{Text: "选中：" + chosen}, nil
}
