package assistant

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/models"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/skills"
)

// 想法可以是一句话，也可以是从别处复制来的长提示词。
const maxIdeaRunes = 20000

// DraftPersona 按一段想法写出人设，不保存。base 不为空时在它的基础上修改。
func (a *Assistant) DraftPersona(ctx context.Context, idea string, base *persona.Persona) (*persona.Persona, error) {
	idea = strings.TrimSpace(idea)
	if idea == "" || utf8.RuneCountInString(idea) > maxIdeaRunes {
		return nil, fmt.Errorf("%w: 想法必须为 1-%d 字", persona.ErrInvalid, maxIdeaRunes)
	}
	prompt := "想法：" + idea
	system := skills.Persona() + "\n本次是后台写卡，只输出一个 JSON 对象，不运行试聊、不输出验收报告。"
	var out personaDraft
	if base == nil {
		system += "\n新建时写完整卡，包括分别设计的 humor（幽默与创意）和 familiarity（熟悉过程）。"
	} else {
		system += "\n改写时仅输出本次明确要求改动的字段，participation 也只输出改动的子项。清空文本用空字符串，省略表示原样保留；不要替旧卡补写本次未提及的 humor 或 familiarity。"
		card := *base
		// 本机绑定和素材地址不交给模型，也不接受它生成的值。
		card.ID, card.Avatar, card.VoiceHints, card.VoiceIDs, card.StickerGroups = "", "", nil, nil, nil
		// 改写时不能把“从不”误当成没填，让模型重新挑一个概率。
		raw, err := json.Marshal(struct {
			persona.Persona
			StateChance   float64 `json:"state_chance"`
			StickerChance float64 `json:"sticker_chance"`
		}{card, card.StateChance, card.StickerChance})
		if err != nil {
			return nil, err
		}
		prompt += "\n\n现有的卡：\n" + string(raw)
		out.base = raw
	}
	if err := a.Models.GenerateJSON(ctx, models.Call{Task: models.TaskChat}, system, llm.UserText(prompt), &out); err != nil {
		return nil, err
	}
	card := out.card
	card.ID, card.Avatar, card.VoiceHints, card.VoiceIDs, card.StickerGroups = "", "", nil, nil, nil
	if base != nil {
		card.ID, card.Avatar, card.VoiceHints, card.VoiceIDs, card.StickerGroups = base.ID, base.Avatar, base.VoiceHints, base.VoiceIDs, base.StickerGroups
		card.Name = cmp.Or(strings.TrimSpace(card.Name), base.Name)
	}
	draft := card.Tidy()
	if err := draft.Validate(); err != nil {
		return nil, err
	}
	return draft, nil
}

type personaDraft struct {
	base []byte
	card persona.Persona
}

// UnmarshalJSON 每次都从原卡开始合并，解析失败的回答不能给下一次尝试留下改动。
func (d *personaDraft) UnmarshalJSON(raw []byte) error {
	var card persona.Persona
	if d.base != nil {
		if err := json.Unmarshal(d.base, &card); err != nil {
			return err
		}
	}
	if err := json.Unmarshal(raw, &card); err != nil {
		return err
	}
	d.card = card
	return nil
}
