package assistant

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/mood"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/internal/site"
	"github.com/VOD-Studio/mofubot/protocol"
)

// Speech 是一次聊天窗口之外的发言，例如在网站的聊天室里。
type Speech struct {
	Site   *site.Site
	RoomID string
	// Speaker 是要回应的人，没有具体的人时为空。
	Speaker Speaker
	// Persona 替换网站选用的人设，例如平台账号自己的，或者试聊时还没有保存的。
	Persona *persona.Persona
	// Mood 是心情属于谁，见 mood.Key，留空时用网站的。
	Mood string
	// Watch 在回答有进展时调用，steps 是到目前为止的过程，text 是已经写出的部分。通常为空。
	Watch func(steps []protocol.Step, text string)
	// Rules 说明所处的场景与输出要求，对同一场景保持不变。
	Rules string
	// Note 从人设里取出这个场合的补充要求，为空时不使用。
	Note func(persona.Persona) string
	// Situation 是这一次的情况，包含需要回应的内容。
	Situation string
	// Text 是触发发言的文本，供扩展判断相关性。
	Text string
	// Called 表示对方在叫它，而不是它主动接话。
	Called bool
	// Direct 表示私聊，Comments 表示评论区，Scene 说明具体交互场景。
	Direct   bool
	Comments bool
	Scene    string
	// TurnEmotion 是本轮已知的即时情绪（如旁听 consider 产出），零额外模型调用。
	TurnEmotion mood.TurnEmotion
	// VoiceBias、VoiceCues、BehaviorNotes、LengthHint 来自发言前行为决策聚合。
	VoiceBias     float64
	VoiceCues     []VoiceCue
	BehaviorNotes []string
	LengthHint    string
	// Images 是需要直接给模型看的图片，使用 data URL。模型不能看图时不要提供。
	Images []string
	// Files 是需要原生交给模型阅读的文件（例如 PDF）。
	Files []llm.File
	// NoPictures 表示这里不能发图片。
	NoPictures bool
	// Voice 表示这里可以发语音。
	Voice bool
	// CanSendFiles 表示这里可以发送文件。
	CanSendFiles bool
	// Cards 表示这里可以用卡片分享网站的内容。
	Cards bool
	// Reactions 是聊天室里可用于给消息点表情回应的选项；非空且提供 ResolveMessage 时开放 mofu_react 工具。
	Reactions []string
	// ResolveMessage 把聊天记录里的序号或 "quote" 换算成真实消息 ID，供 mofu_react 使用。
	ResolveMessage func(ref string) (string, error)
	// Own 决定能使用哪些以 MofuBot 账号执行的功能，为空时都不能使用。
	Own func(protocol.Function) bool
	// MessageID 是正在回应的消息，过后才有结果的事用它引用原话，没有明确回应谁时为空。
	MessageID string
	// Asker 指向提出要求的消息，为空时不能代办任何事情。
	Asker *protocol.ChatAsker
	// Functions 是网站随这条消息提供的功能，Asker 为空时不能使用。
	Functions []protocol.Function
	// Arguments 在提交之前换算这些功能的参数，例如把消息序号换成编号。
	Arguments func(protocol.Function, json.RawMessage) (json.RawMessage, error)
	// Admin 表示提出要求的人是网站管理员。
	Admin bool
	// Commit 在发布或请人确认之前调用，返回 false 时不再继续。在那之后不应再打断这次发言。
	Commit func() bool
	// Rich 表示这里能显示计划、现成的答案和推荐。
	Rich bool
	// Approve 请提出要求的人同意需要确认的工具，为空时这些工具不能用。
	Approve Approver
	// Once 表示最多成功发布一次，网站拒绝后可以修改再试。
	Once bool
}

// Publication 是一次以 MofuBot 账号执行的发布。
type Publication struct {
	Function  string
	Arguments json.RawMessage
	// Status 是 ok、error 或 unknown。
	Status string
}

// Spoken 是一次发言的结果。
type Spoken struct {
	Text string
	// Truncated 表示写到模型的长度上限，话没有说完。
	Truncated bool
	// Sticker 是附带的表情，格式同 Extra.Sticker。
	Sticker string
	// Pictures 是生成的图片，使用 data URL。
	Pictures []string
	// Voice 是要说的一段话，没有时为 nil。
	Voice *Voice
	// Files 是要发出的文件。
	Files []protocol.ChatFile
	// Cards 是要分享的内容。
	Cards []protocol.ChatCard
	// Reactions 是要对聊天消息添加或取消的表情回应。
	Reactions []protocol.ChatReaction
	// Choices 与 Picks 是随发言给出的答案和推荐。
	Choices []protocol.Choice
	Picks   *protocol.Picks
	// Model 与 Tokens 是写回答的模型和用量，管理员没有打开显示时为空。出错时也有。
	Model  string
	Tokens int
	// Steps 是展示给对方看的过程。
	Steps []protocol.Step
	// Published 是这次用 MofuBot 的账号发布的内容。
	Published []Publication
	// TurnEmotion 记录本轮中模型通过工具（如 mofu_say）给出的即时情绪。
	TurnEmotion mood.TurnEmotion

	finished func(ctx context.Context, reply string)
}

// Delivered 在这次发言真正发出之后调用一次，让扩展做后续处理。
func (s Spoken) Delivered(ctx context.Context) {
	if s.finished != nil {
		s.finished(ctx, s.Text)
	}
}

// Voice 是一段语音与它说的内容。
type Voice struct {
	Text string
	// Data 使用 data URL。
	Data string
}

const (
	maxCards     = 3
	maxReactions = 2
)

// Speak 以访客权限组织一次发言。
//
// 聊天室里的人不止一个，因此只使用公开内容，不读取任何人的记忆，
// 也不提供要在页面上执行的操作。提出要求的人要办的事由网站在聊天室里请本人确认。
func (a *Assistant) Speak(ctx context.Context, s Speech) (Spoken, error) {
	config, err := a.Settings.Get(ctx, s.Site.ID)
	if err != nil {
		return Spoken{}, err
	}
	var p persona.Persona
	if s.Persona != nil {
		p = *s.Persona
	} else if p, err = a.Personas.Get(ctx, config.PersonaID); err != nil {
		return Spoken{}, err
	}
	overview, err := a.Knowledge.Overview(ctx, s.Site.ID)
	if err != nil {
		return Spoken{}, err
	}
	owner := "room:" + s.RoomID
	moodKey := cmp.Or(s.Mood, s.Site.ID)
	var recorded mood.TurnEmotion
	r := &run{Assistant: a, turn: newTurn("", func() {}), req: Request{Site: s.Site, Owner: owner, Text: s.Text}, settings: config, persona: p, own: s.Own, asker: s.Asker, offered: s.Functions, arguments: s.Arguments, askerAdmin: s.Admin, commit: s.Commit, once: s.Once, called: s.Called, watch: s.Watch, approve: s.Approve}
	r.scope = Scope{
		SiteID: s.Site.ID, Owner: owner, Admin: s.Admin, Persona: p, Text: s.Text, CleanText: CleanText(s.Text),
		SetSticker: r.setSticker, Room: true, RoomID: s.RoomID, Direct: s.Direct, Comments: s.Comments,
		Scene: s.Scene, VoiceBias: s.VoiceBias, VoiceCues: s.VoiceCues, TurnEmotion: s.TurnEmotion, MoodKey: moodKey,
		MessageID: s.MessageID, Speaker: s.Speaker, Asks: s.Approve != nil,
		RecordEmotion: func(feeling, tone, cue string) {
			r.mu.Lock()
			recorded = mood.TurnEmotion{Feeling: feeling, Tone: tone, Cue: cue}
			r.mu.Unlock()
		},
	}
	if !s.NoPictures {
		r.scope.AddPicture = func(_ context.Context, mime string, data []byte) error {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.drawn = append(r.drawn, dataURL(mime, data))
			return nil
		}
	}
	var voice *Voice
	if s.Voice {
		r.scope.AddVoice = func(text, mime string, data []byte) { voice = &Voice{Text: text, Data: dataURL(mime, data)} }
	}
	if s.CanSendFiles {
		r.scope.AddFile = func(_ context.Context, name, mime string, data []byte) error {
			if len(data) == 0 || len(data) > MaxFileSize {
				return errors.New("文件不能是空的，也不能超过上限")
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if len(r.sentFiles) >= MaxFiles {
				return errors.New("一次最多发送 4 个文件")
			}
			r.sentFiles = append(r.sentFiles, protocol.NewChatFile(name, mime, data))
			return nil
		}
	}
	situation := s.Situation
	if s.Called {
		// 只在有人找它时介入，旁听到的话不是对它说的。
		if reply := r.intercept(ctx); reply != "" {
			return Spoken{Text: strings.TrimSpace(reply), Sticker: r.extra.Sticker, Files: r.sentFiles, finished: r.finished}, nil
		}
		if r.scope.Text != s.Text {
			situation += "\n要回应的话请按这样理解：" + r.scope.Text
		}
	}
	functions, err := r.functions(ctx)
	if err != nil {
		return Spoken{}, err
	}
	functions = slices.DeleteFunc(functions, func(f protocol.Function) bool {
		return f.Target == protocol.TargetPage || (f.Risk != protocol.RiskRead && !f.Own && r.asker == nil)
	})
	toolbox := r.toolbox(ctx, functions)
	if s.Cards && len(s.Site.Hello.Cards) > 0 {
		toolbox = append(toolbox, r.cardTool())
	}
	if len(s.Reactions) > 0 && s.ResolveMessage != nil {
		toolbox = append(toolbox, r.reactTool(s.Reactions, s.ResolveMessage))
	}

	if s.Rich {
		toolbox = append(toolbox, r.presentTools()...)
	}

	if line := a.Moods.LineWithTurn(ctx, moodKey, p, s.TurnEmotion); line != "" {
		situation = line + "\n" + situation
	}
	notes := append([]string{}, s.BehaviorNotes...)
	if s.LengthHint == "brief" && !s.Admin {
		notes = append(notes, "此刻精力或空闲有限，普通闲聊可以自然简短些，一两句就好；但有正事时照常认真回答。")
	}
	notes = append(notes, r.notes(ctx)...)
	if len(notes) > 0 {
		situation = strings.Join(notes, "\n") + "\n" + situation
	}
	note := ""
	if s.Note != nil {
		note = sceneNote(s.Note(p))
	}
	system := PersonaPrompt(p) + note + sitePrompt(s.Site.Hello, overview, r.hidden) + s.Rules
	message := llm.Message{Role: llm.RoleUser}
	for _, image := range s.Images {
		message.Parts = append(message.Parts, llm.Part{Image: image})
	}
	for _, file := range s.Files {
		f := file
		message.Parts = append(message.Parts, llm.Part{File: &f})
		r.external = true
	}
	message.Parts = append(message.Parts, llm.Part{Text: situation + inCharacter(p)})
	started := time.Now()
	text, err := r.converse(ctx, system, []llm.Message{message}, toolbox)
	r.saveTrace(ctx, started, text, err)
	text = r.linked(text)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err == nil && s.Called && r.made != "" && !strings.Contains(text, r.made) {
		// 对方等着看刚写好的东西，没有给地址时补上。
		text = strings.TrimSpace(text) + "\n" + r.made
	}
	var steps []protocol.Step
	if config.Process != settings.ProcessOff {
		steps = r.process.steps
	}
	model, tokens := "", 0
	if config.Usage {
		model, tokens = r.model, r.tokens
	}
	return Spoken{Truncated: err == nil && r.truncated, Choices: r.choices, Picks: r.picks, Model: model, Tokens: tokens, Steps: steps, Text: strings.TrimSpace(text), Sticker: r.extra.Sticker, Pictures: r.drawn, Voice: voice, Files: r.sentFiles, Cards: r.cards, Reactions: r.reactions, Published: r.published, TurnEmotion: recorded, finished: r.finished}, err
}

// wantsSong 匹配可能想听歌的话。
var wantsSong = regexp.MustCompile(`歌|音乐|曲|(?i:song|music)`)

// cardTool 用网站自己的卡片分享内容，在说完话之后发出。
func (r *run) cardTool() Tool {
	kinds := r.req.Site.Hello.Cards
	types := make([]string, len(kinds))
	var help strings.Builder
	for i, k := range kinds {
		types[i] = k.Type
		help.WriteString("\n- " + k.Type + "（" + k.Title + "）：" + k.Description)
	}
	parameters, _ := json.Marshal(map[string]any{"type": "object", "required": []string{"type", "id"}, "properties": map[string]any{
		"type": map[string]any{"type": "string", "enum": types}, "id": map[string]any{"type": "string"},
	}})
	var hint *regexp.Regexp
	if slices.Contains(types, "song") {
		hint = wantsSong
	}
	return Tool{
		Name: "mofu_share_card", Title: "分享卡片", Quiet: true, Parameters: parameters, Hint: hint,
		Description: "把网站的内容以卡片形式发到聊天室，会跟在你的话后面。分享下面这些内容时都用它，不要在话里写编号或地址：" + help.String(),
		Run: func(_ context.Context, args json.RawMessage) (string, error) {
			var card protocol.ChatCard
			if err := parse(args, &card); err != nil {
				return "", err
			}
			if !slices.Contains(types, card.Type) || strings.TrimSpace(card.ID) == "" || len(card.ID) > 200 {
				return "", toolError("type 或 id 不正确")
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if len(r.cards) >= maxCards {
				return "", toolError("一次最多分享 %d 张卡片", maxCards)
			}
			if !slices.Contains(r.cards, card) {
				r.cards = append(r.cards, card)
			}
			return "卡片会跟在你的话后面发出", nil
		},
	}
}

var (
	// wantsReaction 匹配可能想让它点表情回应的话。
	wantsReaction = regexp.MustCompile(`点[^，。！？\n]{0,8}(表情|回应|赞|\p{So})|点(一)?个|点的呢|贴[^，。！？\n]{0,4}表情|(?i:reaction|\breact\b)|リアクション`)
	// reacted 匹配说自己点过表情的话。只写“点了”时可能在说点菜，要跟着消息或表情才算。
	reacted = regexp.MustCompile(`点啦|(消息|[那这]条)[^，。！？\n]{0,6}[点贴]|[点贴](了|上|好了|上了)?(个|一个)?\s*(表情|回应|\p{So})|(?i:\breacted\b)`)
)

// reactTool 对聊天室里的消息添加或取消表情回应。
func (r *run) reactTool(allowed []string, resolve func(string) (string, error)) Tool {
	parameters, _ := json.Marshal(map[string]any{
		"type":     "object",
		"required": []string{"message", "emoji"},
		"properties": map[string]any{
			"message": map[string]any{
				"type":        "string",
				"description": "要回应的消息在聊天记录里的序号，对方引用的那条填 quote",
			},
			"emoji": map[string]any{
				"type":        "string",
				"enum":        allowed,
				"description": "要贴上去的表情符号或名称",
			},
			"remove": map[string]any{
				"type":        "boolean",
				"description": "为真时表示取消这个表情回应，默认 false",
			},
		},
	})
	return Tool{
		Name: "mofu_react", Title: "表情回应", Quiet: true, Parameters: parameters,
		// 顺手点一个表情不等于办好了对方要的别的事，所以不设置 Settles。
		Hint: wantsReaction, Claim: reacted, Alone: true, Regret: "表情没点上，等会儿再试试",
		Description: "给聊天室里的一条消息点表情回应，可以取消。对方让你点时必须用它，只在文字里写表情不算点上。对方夸你、道谢、说了好消息、发了好玩的东西、把你逗乐或者正难过时，回复的同时顺手点一个；只点表情就够时随后直接输出 [沉默]。平平常常的问答不用点，同一条消息不重复点。",
		Run: func(_ context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Message string `json:"message"`
				Emoji   string `json:"emoji"`
				Remove  bool   `json:"remove"`
			}
			if err := parse(args, &in); err != nil {
				return "", err
			}
			emoji := strings.TrimSpace(in.Emoji)
			if !slices.Contains(allowed, emoji) {
				return "", toolError("不支持这个表情回应：%s", emoji)
			}
			msgID, err := resolve(in.Message)
			if err != nil {
				return "", err
			}
			rx := protocol.ChatReaction{MessageID: msgID, Emoji: emoji, Remove: in.Remove}
			r.mu.Lock()
			defer r.mu.Unlock()
			if len(r.reactions) >= maxReactions {
				return "", toolError("一轮最多点 %d 个表情回应", maxReactions)
			}
			if !slices.Contains(r.reactions, rx) {
				r.reactions = append(r.reactions, rx)
			}
			if rx.Remove {
				return "已安排取消该表情回应", nil
			}
			return "已安排给这条消息点上表情回应；如果不需要再补文字，可以直接输出 [沉默]", nil
		},
	}
}

func dataURL(mime string, data []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// OverBudget 判断网站今天的用量是否已经到上限。
func (a *Assistant) OverBudget(ctx context.Context, siteID string, config settings.Settings) (bool, error) {
	if config.Limits.Tokens <= 0 {
		return false, nil
	}
	used, err := a.Models.TokensSince(ctx, siteID, config.Today())
	return used >= config.Limits.Tokens, err
}
