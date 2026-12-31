package assistant

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

const confirmTimeout = 5 * time.Minute

// pending 是等待用户同意的操作，只有发起对话的人可以决定。
type pending struct {
	siteID, owner string
	decision      chan bool
}

// confirm 请求用户同意执行工具。网站功能不走这里，它们由页面直接向网站确认。
func (r *run) confirm(ctx context.Context, callID, title string, details []protocol.ConfirmationDetail) error {
	// 只有聊天窗口能收到 EventConfirm。聊天室里要网站能请本人答复，否则不能代答或空等。
	if r.approve != nil {
		return r.approve(ctx, title, details)
	}
	if r.scope.Room {
		return &ToolError{Status: "rejected", Message: "这里没有人能同意这项操作"}
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	p := &pending{siteID: r.req.Site.ID, owner: r.req.Owner, decision: make(chan bool, 1)}
	r.Assistant.mu.Lock()
	if r.pending == nil {
		r.pending = map[string]*pending{}
	}
	r.pending[id] = p
	r.Assistant.mu.Unlock()
	defer func() {
		r.Assistant.mu.Lock()
		delete(r.pending, id)
		r.Assistant.mu.Unlock()
	}()
	r.turn.emit(Event{Type: EventConfirm, CallID: callID, Local: true, Confirmation: &protocol.Confirmation{
		ID: id, Title: title, Details: details, ExpiresAt: time.Now().Add(confirmTimeout),
	}})
	timer := time.NewTimer(confirmTimeout)
	defer timer.Stop()
	select {
	case ok := <-p.decision:
		if ok {
			return nil
		}
		return &ToolError{Status: "rejected", Message: "用户没有同意，操作没有执行"}
	case <-timer.C:
		return &ToolError{Status: "rejected", Message: "用户没有在时限内确认，操作没有执行"}
	case <-ctx.Done():
		return &ToolError{Status: "rejected", Message: "对话已停止，操作没有执行"}
	}
}

// Approver 请提出要求的人同意一件事，被拒绝或等不到回答时返回 *ToolError。
type Approver func(ctx context.Context, title string, details []protocol.ConfirmationDetail) error

// active 是正在执行的工具，供工具在运行中与用户沟通。
type active struct {
	run  *run
	id   string
	note func(string)
}

type activeKey struct{}

// Ask 在工具运行中请求用户同意另一件事，被拒绝或等不到回答时返回 *ToolError。
func Ask(ctx context.Context, title string, details []protocol.ConfirmationDetail) error {
	a, ok := ctx.Value(activeKey{}).(active)
	if !ok {
		return &ToolError{Status: "rejected", Message: "这里没有人能同意这项操作"}
	}
	return a.run.confirm(ctx, a.id, title, details)
}

// Progress 在窗口里说明工具正在做什么。
func Progress(ctx context.Context, note string) {
	if a, ok := ctx.Value(activeKey{}).(active); ok {
		a.note(clip(note, 80))
	}
}

// Decide 提交用户对操作的决定。
func (a *Assistant) Decide(siteID, owner, id string, approve bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.pending[id]
	if p == nil || p.siteID != siteID || p.owner != owner {
		return store.ErrNotFound
	}
	delete(a.pending, id)
	p.decision <- approve
	return nil
}

// argumentDetails 如实列出模型填写的参数，让用户看到将要执行的内容。
func argumentDetails(raw, parameters json.RawMessage) []protocol.ConfirmationDetail {
	var described struct {
		Properties map[string]struct {
			Title string `json:"title"`
		} `json:"properties"`
	}
	_ = json.Unmarshal(parameters, &described)
	var args map[string]any
	_ = json.Unmarshal(raw, &args)
	out := make([]protocol.ConfirmationDetail, 0, len(args))
	for _, k := range slices.Sorted(maps.Keys(args)) {
		value, ok := args[k].(string)
		if !ok {
			text, _ := json.Marshal(args[k])
			value = string(text)
		}
		out = append(out, protocol.ConfirmationDetail{Label: cmp.Or(described.Properties[k].Title, k), Value: clip(value, 500)})
	}
	return out
}

// CustomCommandSource 是后台自定义指令在帮助列表里的分组名称。
const CustomCommandSource = "自定义指令"

// ReplyButton 是命令回复下面的网址按钮。
type ReplyButton struct {
	Text string
	URL  string
}

// Reply 是命令返回的格式化回复。
type Reply struct {
	Text      string
	Rich      bool
	NoPreview bool
	Buttons   [][]ReplyButton
}

// Command 是用户以 / 开头直接输入的命令，不经过模型。
type Command struct {
	// Name 用英文，方便在各个平台上输入。
	Name string `json:"name"`
	// Aliases 也能使用，输入时可以提示，命令列表里不单独列出。
	Aliases     []string `json:"aliases,omitempty"`
	Description string   `json:"description"`
	// Locales 是说明的其他写法，键是 en、ja 这样的语言代码。
	Locales map[string]string `json:"locales,omitempty"`
	// Source 是提供它的插件的名称，MofuBot 自己的命令为空。
	Source string `json:"source,omitempty"`
	// Admin 表示只有网站管理员看得到、用得了。
	Admin bool `json:"admin,omitempty"`
	// Manual 表示默认需要手动输入，只有约定的面板入口能放进相应人群的菜单。
	Manual bool `json:"-"`
	// Mention 表示在群里要 @ 它才执行。
	Mention  bool                                                   `json:"-"`
	Run      func(ctx context.Context, args string) (string, error) `json:"-"`
	RunReply func(ctx context.Context, args string) (Reply, error)  `json:"-"`
}

// Execute 执行命令并返回带格式与按钮的回复。
func (c Command) Execute(ctx context.Context, args string) (Reply, error) {
	if c.RunReply != nil {
		return c.RunReply(ctx, args)
	}
	if c.Run == nil {
		return Reply{}, nil
	}
	text, err := c.Run(ctx, args)
	return Reply{Text: text}, err
}

// FormatButtonsMarkdown 在不支持按钮的界面里把网址按钮附在正文后面。
func FormatButtonsMarkdown(text string, rows [][]ReplyButton) string {
	var links []string
	for _, row := range rows {
		for _, b := range row {
			if b.Text != "" && b.URL != "" {
				links = append(links, fmt.Sprintf("- [%s](%s)", b.Text, b.URL))
			}
		}
	}
	if len(links) == 0 {
		return text
	}
	if strings.TrimSpace(text) == "" {
		return strings.Join(links, "\n")
	}
	return strings.TrimRight(text, "\n") + "\n\n" + strings.Join(links, "\n")
}

// Match 返回名称或别名为 name 的命令，没有时为 -1。名称优先于别名。
func Match(commands []Command, name string) int {
	if i := slices.IndexFunc(commands, func(c Command) bool { return c.Name == name }); i >= 0 {
		return i
	}
	return slices.IndexFunc(commands, func(c Command) bool { return slices.Contains(c.Aliases, name) })
}

var richEscaper = strings.NewReplacer(`\`, `\\`, "`", "\\`", `*`, `\*`, `[`, `\[`, `<`, `\<`)

// Help 写出按来源分组的命令列表（标准 Markdown，用于网页聊天窗口等）。
func Help(commands []Command) string {
	return formatHelp(commands, false)
}

// HelpReply 写出带卡片引用块与折叠区块的命令列表（用于 Telegram 等支持富文本的平台）。
func HelpReply(commands []Command) Reply {
	return Reply{Text: formatHelp(commands, true), Rich: true, NoPreview: true}
}

func formatHelp(commands []Command, collapsible bool) string {
	type group struct {
		source string
		title  string
		items  []Command
	}
	seen := map[string]bool{}
	bySource := map[string]*group{}
	order := []string{}
	for _, c := range commands {
		if seen[c.Name] {
			continue
		}
		seen[c.Name] = true
		g := bySource[c.Source]
		if g == nil {
			title := c.Source
			if title == "" {
				title = "基础命令"
			}
			g = &group{source: c.Source, title: title}
			bySource[c.Source] = g
			order = append(order, c.Source)
		}
		g.items = append(g.items, c)
	}
	if len(order) == 0 {
		return "现在没有可以使用的命令。"
	}
	// 基础命令排第一，自定义指令紧随其后，其余插件保持原顺序。
	sorted := make([]*group, 0, len(order))
	if g := bySource[""]; g != nil {
		sorted = append(sorted, g)
	}
	if g := bySource[CustomCommandSource]; g != nil {
		sorted = append(sorted, g)
	}
	for _, src := range order {
		if src != "" && src != CustomCommandSource {
			sorted = append(sorted, bySource[src])
		}
	}

	var b strings.Builder
	b.WriteString("**可用命令**")
	for _, g := range sorted {
		b.WriteString("\n\n**")
		b.WriteString(richEscaper.Replace(g.title))
		b.WriteString("**")
		prefix := "> "
		if collapsible && len(g.items) >= 5 {
			prefix = ">> "
		}
		for _, c := range g.items {
			b.WriteByte('\n')
			b.WriteString(prefix)
			b.WriteByte('/')
			b.WriteString(c.Name)
			desc := strings.TrimSpace(c.Description)
			if c.Mention || desc != "" {
				b.WriteString(" · ")
			}
			if c.Mention {
				b.WriteString("@ 我，")
			}
			b.WriteString(richEscaper.Replace(desc))
		}
	}
	return b.String()
}

// HelpCommand 列出当前可以使用的命令。
const HelpCommand = "help"

// Commands 返回当前用户可以使用的命令。
func (a *Assistant) Commands(ctx context.Context, s Scope) []Command {
	out := []Command{}
	for _, e := range a.Extensions {
		c, ok := e.(Commander)
		if !ok {
			continue
		}
		for _, command := range c.Commands(ctx, s) {
			if command.Name != HelpCommand && !slices.ContainsFunc(out, func(v Command) bool { return v.Name == command.Name }) {
				out = append(out, command)
			}
		}
	}
	if len(out) > 0 {
		out = append(out, Command{
			Name: HelpCommand, Description: "查看可用的命令",
			Locales: map[string]string{"en": "See what I can do", "ja": "使えるコマンドを見ます"},
			Mention: s.Room,
			Run:     func(context.Context, string) (string, error) { return Help(out), nil },
		})
	}
	return out
}
