package connect

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/internal/assistant"
)

// CommandButton 是自定义指令回复下面的网址按钮。
type CommandButton struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

// CustomCommand 是管理员配置的快捷斜杠指令，不经过模型直接返回预设内容与按钮。
type CustomCommand struct {
	assistant.Audience
	Enabled     bool            `json:"enabled"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Reply       string          `json:"reply"`
	Buttons     []CommandButton `json:"buttons"`
	NoPreview   bool            `json:"no_preview"`
}

const (
	maxCommands       = 50
	maxCommandButtons = 10
)

var (
	commandName      = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	reservedCommands = []string{"help", "start", "skills", "quiet", "wake", "forget", "remember", "bind", "teach", "changelog", "apps"}
)

func (v *CustomCommand) normalize() error {
	v.Normalize()
	if !v.Valid() {
		return fmt.Errorf("%w: 使用范围不正确", ErrInvalid)
	}
	v.Name = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(v.Name), "/"))
	if !commandName.MatchString(v.Name) {
		return fmt.Errorf("%w: 指令名最多 32 位，需以小写字母开头，只含小写字母、数字和下划线", ErrInvalid)
	}
	if slices.Contains(reservedCommands, v.Name) {
		return fmt.Errorf("%w: 指令名 %s 为内置保留名称", ErrInvalid, v.Name)
	}
	v.Description = strings.Join(strings.Fields(v.Description), " ")
	if n := utf8.RuneCountInString(v.Description); n == 0 || n > 120 {
		return fmt.Errorf("%w: 指令说明需要 1-120 字", ErrInvalid)
	}
	if !utf8.ValidString(v.Reply) || strings.ContainsRune(v.Reply, 0) {
		return fmt.Errorf("%w: 指令回复内容需要 1-4000 字", ErrInvalid)
	}
	v.Reply = strings.TrimSpace(strings.ReplaceAll(strings.TrimPrefix(v.Reply, "\ufeff"), "\r\n", "\n"))
	if n := utf8.RuneCountInString(v.Reply); n == 0 || n > 4000 {
		return fmt.Errorf("%w: 指令回复内容需要 1-4000 字", ErrInvalid)
	}
	if len(v.Buttons) > maxCommandButtons {
		return fmt.Errorf("%w: 单条指令最多添加 %d 个链接按钮", ErrInvalid, maxCommandButtons)
	}
	buttons := make([]CommandButton, 0, len(v.Buttons))
	for _, b := range v.Buttons {
		text := strings.Join(strings.Fields(b.Text), " ")
		rawURL := strings.TrimSpace(b.URL)
		if text == "" && rawURL == "" {
			continue
		}
		u, err := url.Parse(rawURL)
		if n := utf8.RuneCountInString(text); n == 0 || n > 40 || err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return fmt.Errorf("%w: 链接按钮需要填写 1-40 字的名称和有效的 HTTP(S) 地址", ErrInvalid)
		}
		buttons = append(buttons, CommandButton{Text: text, URL: rawURL})
	}
	v.Buttons = buttons
	return nil
}

func prepareCommands(list []CustomCommand) ([]CustomCommand, error) {
	if len(list) > maxCommands {
		return nil, fmt.Errorf("%w: 最多保存 %d 条自定义指令", ErrInvalid, maxCommands)
	}
	out := make([]CustomCommand, 0, len(list))
	for _, v := range list {
		if err := v.normalize(); err != nil {
			return nil, err
		}
		if slices.ContainsFunc(out, func(other CustomCommand) bool { return other.Name == v.Name }) {
			return nil, fmt.Errorf("%w: 指令名 %s 已经使用", ErrInvalid, v.Name)
		}
		out = append(out, v)
	}
	return out, nil
}

func (v CustomCommand) available(scope assistant.Scope) bool {
	return v.Enabled && v.Allows(scope)
}

// commandButtonRows 把较短的按钮两两并排，较长的按钮独占一行，避免在 Telegram 里被截断。
func commandButtonRows(buttons []CommandButton) [][]assistant.ReplyButton {
	var rows [][]assistant.ReplyButton
	var current []assistant.ReplyButton
	flush := func() {
		if len(current) > 0 {
			rows = append(rows, current)
			current = nil
		}
	}
	for _, b := range buttons {
		item := assistant.ReplyButton{Text: b.Text, URL: b.URL}
		if utf8.RuneCountInString(b.Text) > 12 {
			flush()
			rows = append(rows, []assistant.ReplyButton{item})
			continue
		}
		current = append(current, item)
		if len(current) == 2 {
			flush()
		}
	}
	flush()
	return rows
}

func (s *Service) customCommands(scope assistant.Scope) []assistant.Command {
	if scope.Comments {
		return nil
	}
	var out []assistant.Command
	for _, v := range s.settings.Commands {
		if !v.available(scope) {
			continue
		}
		cmd := v
		rows := commandButtonRows(cmd.Buttons)
		out = append(out, assistant.Command{
			Name:        cmd.Name,
			Description: cmd.Description,
			Source:      assistant.CustomCommandSource,
			Admin:       cmd.Access == assistant.AccessAdmins && len(cmd.Rooms) == 0,
			Run: func(context.Context, string) (string, error) {
				return assistant.FormatButtonsMarkdown(cmd.Reply, rows), nil
			},
			RunReply: func(context.Context, string) (assistant.Reply, error) {
				return assistant.Reply{
					Text:      cmd.Reply,
					Rich:      true,
					NoPreview: cmd.NoPreview,
					Buttons:   rows,
				}, nil
			},
		})
	}
	return out
}
