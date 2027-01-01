// Package assistant 组织一轮对话：准备上下文、调用模型、执行工具、保存结果。
package assistant

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/internal/broker"
	"github.com/VOD-Studio/mofubot/internal/knowledge"
	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/meme"
	"github.com/VOD-Studio/mofubot/internal/models"
	"github.com/VOD-Studio/mofubot/internal/mood"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	// maxSteps 限制一轮中模型与工具往返的次数，防止循环调用耗尽额度。
	maxSteps = 16
	// turnTimeout 需要覆盖等待用户确认的时间。
	turnTimeout = 20 * time.Minute
	// MaxMessageRunes 是单条用户消息的长度上限。
	MaxMessageRunes = 8000
)

var (
	// ErrBusy 表示同一对话上一轮还没有结束。
	ErrBusy = errors.New("上一条消息还没有回答完")
	// ErrInvalid 表示消息不合法。
	ErrInvalid = errors.New("消息无效")
)

// Extension 为对话增加能力，记忆、表情包和插件都通过它接入。
type Extension interface {
	// Tools 返回这一轮可用的工具。
	Tools(ctx context.Context, t Scope) []Tool
	// Context 返回附加在当前消息前的信息，没有时为空。
	Context(ctx context.Context, t Scope) string
	// After 在回答保存后调用，用于学习。它在后台执行，不影响回答。
	After(ctx context.Context, t Scope, reply string)
}

// Commander 由提供命令的扩展实现。
type Commander interface {
	Commands(ctx context.Context, t Scope) []Command
}

// Interceptor 由需要在回答前介入的扩展实现。
type Interceptor interface {
	// Before 返回交给模型的文本；reply 不为空时直接作为回答，不再调用模型。
	Before(ctx context.Context, t Scope) (text, reply string)
}

// Scope 是扩展可以看到的对话信息。
type Scope struct {
	SiteID         string
	ConversationID string
	// UserMessageID 是聊天窗口中本次用户发言的记录编号，不是聊天室的 MessageID。
	UserMessageID int64
	// Owner 形如 user:<id> 或 guest:<id>。
	Owner    string
	Identity *protocol.Identity
	// Admin 表示对方是网站管理员。在聊天室里只有直接找它说话时才为真。
	Admin   bool
	Persona persona.Persona
	Text    string
	// SetSticker 让回答附带一张表情，path 是图片在本服务上的路径，也可以是 data URL。
	// credit 是图片的署名，可以为空。
	SetSticker func(path string, credit *Source)
	// Room 表示在聊天室或评论区里发言。
	Room bool
	// RoomID 是所在的聊天室，不在聊天室里或没有对应的聊天室时为空。
	RoomID string
	// Direct 表示私聊，Comments 表示评论区。
	Direct   bool
	Comments bool
	// Scene 说明当前对话场景（overheard、mentioned、direct、widget、comment、proactive）。
	Scene string
	// CleanText 是去掉前导 @提及 后的文本。
	CleanText string
	// Lang 是语言代码，如 zh、en、ja。
	Lang string
	// VoiceBias 是行为建议对主动语音概率的倍率，<=0 时视为不调整（1.0）。
	VoiceBias float64
	// VoiceCues 是角色状态对本次声音表现的轻量提示。
	VoiceCues []VoiceCue
	// TurnEmotion 是本轮已知的即时情绪（例如旁听判断产出）。
	TurnEmotion mood.TurnEmotion
	// RecordEmotion 在本轮模型输出即时情绪（如调用 mofu_say）时记下，供本轮语音和回复后情绪平滑融合使用。
	RecordEmotion func(feeling, tone, cue string)
	// MoodKey 是宿主内部使用的心情隔离键（见 mood.Key / mood.WidgetKey），不暴露给插件。
	MoodKey string
	// MessageID 是聊天室里正在回应的消息，没有明确回应谁时为空。
	MessageID string
	// Message 是聊天室里引起这次调用的消息，只交给有权限看的插件。
	Message *plugin.ChatMessage
	// Speaker 是聊天室里正在回应的人，窗口里为空，看 Owner 即可。
	Speaker Speaker
	// Asks 表示这个聊天室里能请提出要求的人同意，需要确认的工具可以用。
	Asks bool
	// AddPicture 让回答附带一张生成的图片，当前场景不能发图时为空。
	AddPicture func(ctx context.Context, mime string, data []byte) error
	// AddVoice 让回答附带一段语音，text 是说的内容，当前场景不能发语音时为空。
	AddVoice func(text, mime string, data []byte)
	// AddFile 让回答附带一个文件，当前场景不能发文件时为空。
	AddFile func(ctx context.Context, name, mime string, data []byte) error
}

// Speaker 是聊天室里的一个人。
type Speaker struct {
	// ID 是网站用户时形如 user:<id>，来自其他平台且没有绑定账号时是平台上的编号。
	ID, Name string
}

// Assistant 管理全部对话。
type Assistant struct {
	DB         *store.DB
	Sites      *site.Service
	Broker     *broker.Broker
	Models     *models.Service
	Knowledge  *knowledge.Index
	Personas   *persona.Service
	Settings   *settings.Service
	Moods      *mood.Service
	Extensions []Extension
	// Met 在回答里出现来源时调用，用来准备它们的图标，可以为空。
	Met func(ctx context.Context, sources ...Source)

	mu      sync.Mutex
	turns   map[string]*Turn
	pending map[string]*pending
	wg      sync.WaitGroup
}

// Request 是用户发来的一条消息。
type Request struct {
	Site  *site.Site
	Owner string
	// Identity 与 Token 在用户登录时有值，Token 会原样交还网站校验。
	Identity       *protocol.Identity
	Token          string
	ConversationID string
	Text           string
	// Images 是随消息发来的图片，使用 data URL，只接受登录用户的。
	Images []string
	// Files 是随消息发来的文件，只接受登录用户的。
	Files     []protocol.ChatFile
	PageURL   string
	PageTitle string
}

// Active 返回对话正在进行的一轮，没有时为 nil。
func (a *Assistant) Active(conversationID string) *Turn {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.turns[conversationID]
}

// Wait 等待所有进行中的对话结束，用于退出前收尾。
func (a *Assistant) Wait(ctx context.Context) {
	done := make(chan struct{})
	go func() { a.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// Start 保存用户消息并在后台开始回答。
func (a *Assistant) Start(ctx context.Context, req Request) (*Turn, error) {
	req.Text = strings.TrimSpace(req.Text)
	if (req.Text == "" && len(req.Images) == 0 && len(req.Files) == 0) || utf8.RuneCountInString(req.Text) > MaxMessageRunes {
		return nil, fmt.Errorf("%w: 消息必须为 1-%d 字", ErrInvalid, MaxMessageRunes)
	}
	sent, err := parsePictures(req.Images)
	if err != nil {
		return nil, err
	}
	uploaded, err := parseFiles(req.Files)
	if err != nil {
		return nil, err
	}
	if len(sent) > 0 && req.Identity == nil {
		return nil, fmt.Errorf("%w: 登录后才能发图片", ErrInvalid)
	}
	if len(uploaded) > 0 && req.Identity == nil {
		return nil, fmt.Errorf("%w: 登录后才能发文件", ErrInvalid)
	}
	if !a.Models.Ready(ctx, models.TaskChat) {
		return nil, models.ErrNotConfigured
	}
	if len(sent) > 0 && !a.CanSee(ctx) {
		return nil, fmt.Errorf("%w: 现在的模型看不了图片", ErrInvalid)
	}
	config, err := a.Settings.Get(ctx, req.Site.ID)
	if err != nil {
		return nil, err
	}
	p, err := a.Personas.Get(ctx, config.PersonaID)
	if err != nil {
		return nil, err
	}
	var c *Conversation
	if req.ConversationID != "" {
		c, err = a.Conversation(ctx, req.Site.ID, req.Owner, req.ConversationID)
	} else {
		fallbackTitle := "图片"
		if len(sent) == 0 && len(uploaded) > 0 {
			fallbackTitle = uploaded[0].name
		}
		c, err = a.createConversation(ctx, req.Site.ID, req.Owner, cmp.Or(req.Text, fallbackTitle))
	}
	if err != nil {
		return nil, err
	}

	turnCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), turnTimeout)
	turn := newTurn(c.ID, cancel)
	a.mu.Lock()
	if a.turns == nil {
		a.turns = map[string]*Turn{}
	}
	if a.turns[c.ID] != nil {
		a.mu.Unlock()
		cancel()
		return nil, ErrBusy
	}
	a.turns[c.ID] = turn
	a.mu.Unlock()
	release := func() {
		a.mu.Lock()
		delete(a.turns, c.ID)
		a.mu.Unlock()
		turn.finish()
		cancel()
	}

	past, err := a.recent(ctx, c)
	var extra Extra
	var images []string
	for _, p := range sent {
		if err != nil {
			break
		}
		var path string
		path, err = a.savePicture(ctx, c.ID, p.mime, p.data)
		extra.Pictures, images = append(extra.Pictures, path), append(images, dataURL(p.mime, p.data))
	}
	for _, uf := range uploaded {
		if err != nil {
			break
		}
		var att Attachment
		att, err = a.saveAttachment(ctx, c.ID, uf.name, uf.mime, uf.data)
		extra.Files = append(extra.Files, att)
	}
	var asked int64
	if err == nil {
		asked, err = a.saveMessage(ctx, c.ID, "user", req.Text, extra)
	}
	if err != nil {
		release()
		return nil, err
	}
	r := &run{Assistant: a, turn: turn, req: req, conversation: c, settings: config, persona: p, asked: asked, images: images, uploaded: uploaded}
	moodKey := mood.WidgetKey(req.Site.ID, req.Owner, "")
	r.scope = Scope{
		SiteID: req.Site.ID, ConversationID: c.ID, UserMessageID: asked, Owner: req.Owner, Identity: req.Identity,
		Admin: req.Identity != nil && req.Identity.Admin, Persona: p,
		Direct: true, Scene: "widget", Text: req.Text, CleanText: CleanText(req.Text), MoodKey: moodKey,
		SetSticker: r.setSticker, AddPicture: r.addPicture, AddFile: r.addFile,
		RecordEmotion: func(feeling, tone, cue string) {
			a.Moods.ApplyTurn(ctx, moodKey, p, mood.TurnEmotion{Feeling: feeling, Tone: tone, Cue: cue})
		},
	}
	turn.emit(Event{Type: EventStart, ConversationID: c.ID})
	a.wg.Go(func() {
		defer release()
		defer func() {
			if v := recover(); v != nil {
				slog.Error("对话处理崩溃", "conversation", c.ID, "panic", v)
				turn.emit(Event{Type: EventError, Text: "处理时出错了，请再试一次。"})
			}
		}()
		r.execute(turnCtx, past)
	})
	return turn, nil
}

// Answer 以未登录访客的身份回答一个问题，不留下对话，供检查回答质量。
func (a *Assistant) Answer(ctx context.Context, current *site.Site, text string) (reply string, sources []Source, err error) {
	owner := "guest:" + store.NewID("exam")
	turn, err := a.Start(ctx, Request{Site: current, Owner: owner, Text: text})
	if err != nil {
		return "", nil, err
	}
	defer func() {
		turn.Stop()
		if e := a.DeleteConversation(context.WithoutCancel(ctx), current.ID, owner, turn.ConversationID); err == nil {
			err = e
		}
	}()
	err = turn.Follow(ctx, 0, func(_ int, e Event) error {
		switch e.Type {
		case EventDone:
			reply = e.Text
			if e.Data != nil {
				sources = e.Data.Sources
			}
		case EventError:
			return errors.New(e.Text)
		case EventPageCall, EventConfirm:
			return errors.New("它想在页面上操作或请人确认，不能用来检查")
		}
		return nil
	})
	return reply, sources, err
}

// run 是一轮对话的执行状态。
type run struct {
	*Assistant
	turn         *Turn
	req          Request
	conversation *Conversation
	settings     settings.Settings
	persona      persona.Persona
	scope        Scope
	page         *protocol.Document
	// asked 是对方这条消息的编号，images 是随它发来的图片，seenText 是图片的描述。
	asked    int64
	images   []string
	seenText string
	uploaded []uploadedFile
	readText string

	mu    sync.Mutex
	extra Extra
	// process 是展示给对方看的过程，watch 在它变化时调用，只用在聊天室里。
	process process
	watch   func(steps []protocol.Step, text string)
	// seen 是本轮检索到的内容，只有它们能成为引用来源。
	seen map[string]Source
	// external 表示本轮已经读过别人写的内容。
	external bool
	// hidden 是没有直接交给模型、要先查找的工具。
	hidden []Tool
	// results 是太长而没有完整交给模型的工具结果。
	results [][]rune
	// worked 是本轮成功过的工具。
	worked []string
	// tried 是本轮用过的工具，不论成败。
	tried []string
	// called 表示对方在叫它，只用在聊天室里。
	called bool
	// checked 表示已经核对过对方要的事，owed 是核对后仍可能没有做的工具，cards 是要分享的卡片，reactions 是要点的表情回应。
	checked   bool
	owed      string
	cards     []protocol.ChatCard
	reactions []protocol.ChatReaction
	// truncated 表示回答写到长度上限就断了。
	truncated bool
	// choices 与 picks 是随发言给出的答案和推荐。
	choices []protocol.Choice
	picks   *protocol.Picks
	// approve 在聊天室里请提出要求的人同意，为空时这里没有人能同意。
	approve Approver
	// model 与 tokens 是写回答的模型和这一轮的用量。
	model  string
	tokens int
	// paths 是见过的站内路径与它们的完整地址，made 是刚发布的内容的地址。
	paths map[string]string
	made  string
	// subtask 表示这是另一轮里分出来的子任务，只能查资料。
	subtask bool
	trace   Trace
	// drawn 是本轮画好、还没有随发布交给网站的图片，使用 data URL。
	drawn []string
	// sentFiles 是聊天室这一轮要发出的文件。
	sentFiles []protocol.ChatFile
	// own 判断能否使用以 MofuBot 账号执行的功能，commit 在执行前调用，返回 false 表示本轮已被打断。
	own       func(protocol.Function) bool
	commit    func() bool
	once      bool
	published []Publication
	// asker 指向聊天室里提出要求的消息，proposed 是这次已经请对方确认的次数。
	asker *protocol.ChatAsker
	// offered 是随这条消息提供的功能，arguments 换算它们的参数。
	offered    []protocol.Function
	arguments  func(protocol.Function, json.RawMessage) (json.RawMessage, error)
	askerAdmin bool
	proposed   int
}

func (r *run) setSticker(path string, credit *Source) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.extra.Sticker, r.extra.StickerCredit = path, credit
}

// addPicture 保存图片，窗口按路径读取。
func (r *run) addPicture(ctx context.Context, mime string, data []byte) error {
	path, err := r.savePicture(ctx, r.conversation.ID, mime, data)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.extra.Pictures = append(r.extra.Pictures, path)
	r.drawn = append(r.drawn, dataURL(mime, data))
	return nil
}

func (r *run) execute(ctx context.Context, past []StoredMessage) {
	started := time.Now()
	reply, err := r.answer(ctx, past)
	defer func() { r.saveTrace(ctx, started, reply, err) }()
	// 用户停止或超时后，已经生成的内容和已执行的操作仍要保存。
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	r.mu.Lock()
	extra := r.extra
	extra.Sources = r.cited(reply)
	if r.settings.Process != settings.ProcessOff {
		extra.Steps = r.process.steps
	}
	r.mu.Unlock()
	attached := extra.Sticker != "" || len(extra.Pictures) > 0 || len(extra.Files) > 0
	if reply == "" && err == nil && !attached {
		err = errors.New("模型没有返回内容")
	}
	if reply != "" || attached || len(extra.Actions) > 0 {
		id, saveErr := r.saveMessage(saveCtx, r.conversation.ID, "assistant", reply, extra.withoutThoughts())
		if saveErr != nil {
			slog.Error("保存回答失败", "conversation", r.conversation.ID, "error", saveErr)
		} else if err == nil || errors.Is(err, context.Canceled) {
			r.turn.emit(Event{Type: EventDone, MessageID: id, Text: reply, Data: &extra})
		}
	}
	switch {
	case err == nil:
		who := "访客"
		if r.req.Identity != nil {
			who = r.req.Identity.Name
		}
		slog.Info(fmt.Sprintf("在聊天窗口里回应了%s，用了 %.1f 秒", who, time.Since(started).Seconds()), "site", r.req.Site.ID)
		r.wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
			defer cancel()
			r.describe(ctx)
			r.saveReadSummary(ctx)
			if err := r.summarize(ctx, r.conversation); err != nil {
				slog.Warn("概括对话失败", "conversation", r.conversation.ID, "error", err)
			}
			r.finished(ctx, reply)
		})
	case errors.Is(err, context.Canceled):
		if reply == "" {
			r.turn.emit(Event{Type: EventError, Text: "已停止。"})
		}
	default:
		slog.Error("对话失败", "conversation", r.conversation.ID, "error", err)
		r.turn.emit(Event{Type: EventError, Text: publicError(err)})
	}
}

// Problem 说明这次为什么没有说完，可以给任何人看。
func Problem(err error) string { return publicError(err) }

// ErrOverBudget 表示网站今天的用量到了管理员设的上限。
var ErrOverBudget = errors.New("今天的用量到上限了")

// Reason 说明 err 属于哪一类，都不是时为空。
func Reason(err error) protocol.ProcessReason {
	_, answered := errors.AsType[*llm.APIError](err)
	_, unreachable := errors.AsType[net.Error](err)
	switch {
	case errors.Is(err, ErrOverBudget), llm.KeyTrouble(err) == llm.KeyBroke:
		return protocol.ReasonQuota
	case errors.Is(err, context.DeadlineExceeded):
		return protocol.ReasonTimeout
	case errors.Is(err, models.ErrNotConfigured), answered, unreachable:
		return protocol.ReasonModel
	}
	return ""
}

// publicError 不把供应商的错误细节展示给访客，完整原因在日志与用量记录中。
func publicError(err error) string {
	switch {
	case Reason(err) == protocol.ReasonQuota:
		return "额度用完了。"
	case errors.Is(err, models.ErrNotConfigured):
		return "还没有配置可用的模型。"
	case errors.Is(err, context.DeadlineExceeded):
		return "等待太久，这次没有完成。"
	}
	return "模型暂时没有响应，请稍后再试。"
}

// answer 依次尝试命令、扩展的直接回答，最后才调用模型。
func (r *run) answer(ctx context.Context, past []StoredMessage) (string, error) {
	if rest, ok := strings.CutPrefix(r.req.Text, "/"); ok {
		name, args := rest, ""
		if i := strings.IndexFunc(rest, unicode.IsSpace); i >= 0 {
			name, args = rest[:i], rest[i:]
		}
		commands := r.Commands(ctx, r.scope)
		if i := Match(commands, name); i >= 0 {
			reply, err := commands[i].Execute(ctx, strings.TrimSpace(args))
			if e, ok := errors.AsType[*ToolError](err); ok {
				return e.Message, nil
			}
			return FormatButtonsMarkdown(reply.Text, reply.Buttons), err
		}
	}
	if reply := r.intercept(ctx); reply != "" {
		return reply, nil
	}
	return r.reply(ctx, past)
}

// intercept 让扩展改写对方的话。扩展直接给出回答时返回它，不再调用模型。
func (r *run) intercept(ctx context.Context) (reply string) {
	for _, e := range r.Extensions {
		if i, ok := e.(Interceptor); ok {
			text, reply := i.Before(ctx, r.scope)
			if reply != "" {
				return reply
			}
			r.req.Text, r.scope.Text = text, text
		}
	}
	return ""
}

// finished 在回答保存或发出之后通知扩展。
func (r *run) finished(ctx context.Context, reply string) {
	for _, e := range r.Extensions {
		e.After(ctx, r.scope, reply)
	}
}

func (r *run) reply(ctx context.Context, past []StoredMessage) (string, error) {
	overview, err := r.Knowledge.Overview(ctx, r.req.Site.ID)
	if err != nil {
		return "", err
	}
	if r.req.PageURL != "" {
		if r.page, err = r.Knowledge.ByURL(ctx, r.req.Site.ID, r.req.PageURL); err != nil && !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
	}
	functions, err := r.functions(ctx)
	if err != nil {
		return "", err
	}
	beh := r.Advise(ctx, BehaviorRequest{Scope: r.scope, Timezone: r.settings.Timezone})
	r.scope.VoiceBias = beh.VoiceBias
	r.scope.VoiceCues = beh.VoiceCues
	toolbox := r.toolbox(ctx, functions)
	notes := append([]string{}, beh.ContextNotes...)
	if beh.LengthHint == "brief" && !r.scope.Admin {
		notes = append(notes, "此刻精力或空闲有限，普通闲聊可以自然简短些，一两句就好；但有正事时照常认真回答。")
	}
	notes = append(notes, r.notes(ctx)...)
	if r.conversation.summary != "" {
		notes = append(notes, "这段对话更早的内容概括："+r.conversation.summary)
	}
	images, note := r.look(ctx, past)
	if note != "" {
		notes = append(notes, note)
	}
	fileBlocks, fileImages, nativeFiles, fileNote := r.readFiles(ctx, past)
	if fileNote != "" {
		notes = append(notes, fileNote)
	}
	images = append(images, fileImages...)
	parts := pictures(images)
	for _, f := range nativeFiles {
		file := f
		parts = append(parts, llm.Part{File: &file})
	}
	messages, exchanges := history(past, r.settings.PersonaSince, r.req.Text)
	notes = append(notes, exchanges.Note())
	body := r.contextBlock(r.Moods.Line(ctx, r.scope.MoodKey, r.persona), notes)
	if len(fileBlocks) > 0 {
		body += strings.Join(fileBlocks, "\n\n") + "\n\n"
	}
	body += strings.TrimSpace(inCharacter(r.persona)) + "\n\n" + r.req.Text
	parts = append(parts, llm.Part{Text: body})
	asking := llm.Message{Role: llm.RoleUser, Parts: parts}
	messages = mergeUsers(append(messages, asking))
	return r.converse(ctx, systemPrompt(r.persona, r.req.Site.Hello, overview, r.hidden, r.settings.Prompt(settings.PromptWindow, WindowRules)), messages, toolbox)
}

// notes 收集对方用到的梗和扩展提供的附加信息。
func (r *run) notes(ctx context.Context) (notes []string) {
	if s := meme.Note(r.scope.Text); s != "" {
		notes = append(notes, s)
	}
	for _, e := range r.Extensions {
		if s := strings.TrimSpace(e.Context(ctx, r.scope)); s != "" {
			notes = append(notes, s)
		}
	}
	return notes
}

// converse 让模型与工具往返，直到它给出最终回答。
func (r *run) converse(ctx context.Context, system string, messages []llm.Message, toolbox []Tool) (string, error) {
	specs := make([]llm.ToolSpec, 0, len(toolbox))
	for _, t := range toolbox {
		if t.Missing == "" {
			specs = append(specs, llm.ToolSpec{Name: t.Name, Description: t.Description, Parameters: t.Parameters})
		}
	}
	r.mu.Lock()
	r.trace.System, r.trace.Prompt = clip(system, 4*traceText), clip(messages[len(messages)-1].Text(), traceText)
	r.mu.Unlock()
	var reply strings.Builder
	steps := maxSteps
	if r.subtask {
		steps = subtaskSteps
	}
	retriedFiles := false
	for step := range steps {
		stepText, thought, answered := false, false, time.Time{}
		asked := time.Now()
		r.mu.Lock()
		r.process.asked = asked
		r.mu.Unlock()
		resp, err := r.Models.Generate(ctx, models.Call{Task: models.TaskChat, SiteID: r.req.Site.ID, Observe: r.answered}, llm.Request{System: system, Messages: messages, Tools: specs}, func(d llm.Delta) {
			if d.Thinking != "" {
				thought = true
				r.think(d.Thinking)
			}
			if d.Text == "" {
				return
			}
			if !stepText {
				answered = time.Now()
				r.settle()
			}
			// 工具前后的两段文字之间补上换段，否则会粘在一起。
			switch {
			case stepText || reply.Len() == 0:
			case r.scope.Room:
				reply.Reset() // 聊天室里只发最后写的，用工具之前的自言自语不发
			case !strings.HasSuffix(reply.String(), "\n"):
				reply.WriteString("\n\n")
				if r.settings.Stream {
					r.turn.emit(Event{Type: EventDelta, Text: "\n\n"})
				}
			}
			stepText = true
			reply.WriteString(d.Text)
			r.write(reply.String())
			if r.settings.Stream {
				r.turn.emit(Event{Type: EventDelta, Text: d.Text})
			}
		})
		r.settle()
		if err != nil {
			if !retriedFiles && reply.Len() == 0 && hasNativeFiles(messages) && isFileRejected(err) {
				slog.Warn("模型接口拒绝文件块，退回文字说明重试", "site", r.req.Site.ID, "error", err)
				retriedFiles = true
				messages = stripNativeFiles(messages)
				continue
			}
			return reply.String(), err
		}
		if resp.Thought && !thought {
			if answered.IsZero() {
				answered = time.Now()
			}
			r.ponder(answered.Sub(asked))
		}
		calls := resp.Message.ToolCalls()
		if resp.Refused && reply.Len() == 0 {
			return "这个问题我不方便回答，换个话题吧。", nil
		}
		// 截断时工具参数可能不完整，不能执行。
		if resp.Truncated || (len(calls) == 0 && step == steps-1) {
			r.truncated = resp.Truncated && reply.Len() > 0
			return r.admit(toolbox, reply.String()), nil
		}
		if len(calls) == 0 {
			note, err := r.check(ctx, toolbox, messages[0].Text(), reply.String())
			if err != nil || note == "" {
				return r.admit(toolbox, reply.String()), err
			}
			reply.Reset()
			switch note {
			case writeNote, otherNote, rudeNote:
				// 文字校对只补充固定要求。废稿没发出去，不要让模型误以为对方在反驳它。
				system += "\n" + note
			default:
				// 补做工具可能带回外部内容，需要保留上下文，不能放进系统说明。
				messages = append(messages, resp.Message, llm.UserText(note))
			}
			continue
		}
		results := r.runTools(ctx, toolbox, calls, step == steps-2)
		if err := ctx.Err(); err != nil {
			return reply.String(), err
		}
		if t, _ := r.resolve(toolbox, calls[0]); len(calls) == 1 && t != nil && t.Last && !results.Parts[0].ToolResult.IsError {
			note := ""
			if step < steps-1 {
				if note, err = r.check(ctx, toolbox, messages[0].Text(), reply.String()); err != nil {
					return reply.String(), err
				}
			}
			if note == "" {
				return reply.String(), nil
			}
			reply.Reset()
			results.Parts = append(results.Parts, llm.Part{Text: note})
		}
		messages = append(messages, resp.Message, results)
	}
	return reply.String(), errors.New("工具调用次数过多")
}

const (
	unfulfilledNote = "（系统提醒：你说已经做好了，但这次并没有成功%s，对方什么也收不到。还没试过就现在用 %s 真的做；试过但失败了就如实说。如果你说的不是自己这次做的事，把原来的话再写一遍。只写重新要发的话，不要提到这条提醒。）"
	untriedNote     = "（系统提醒：对方像是要你%s，但你没有动手，只用文字演对方什么也收不到。现在用 %s 真的做，做不了就直说。如果对方不是这个意思，把原来的话再写一遍。只写重新要发的话，不要提到这条提醒。）"
)

// runTools 执行一批工具。只读工具并行，其余按顺序执行，保证写操作的先后。
func (r *run) runTools(ctx context.Context, toolbox []Tool, calls []llm.ToolCall, last bool) llm.Message {
	results := make([]llm.Part, len(calls))
	execute := func(i int, t *Tool, c llm.ToolCall) {
		content, isError := r.runTool(ctx, t, c)
		results[i] = llm.Part{ToolResult: &llm.ToolResult{CallID: c.ID, Name: calls[i].Name, Content: content, IsError: isError}}
	}
	var wg sync.WaitGroup
	for i, c := range calls {
		t, c := r.resolve(toolbox, c)
		if t != nil && t.ReadOnly {
			wg.Go(func() { execute(i, t, c) })
			continue
		}
		wg.Wait()
		execute(i, t, c)
	}
	wg.Wait()
	if last {
		results = append(results, llm.Part{Text: "（工具使用次数已到上限，请根据已有结果直接回答。）"})
	}
	return llm.Message{Role: llm.RoleTool, Parts: results}
}

// cited 返回回答中实际引用的内容。
func (r *run) cited(reply string) []Source {
	var out []Source
	for address, s := range r.seen {
		if address != "" && strings.Contains(reply, address) {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b Source) int { return strings.Index(reply, a.URL) - strings.Index(reply, b.URL) })
	return out
}
