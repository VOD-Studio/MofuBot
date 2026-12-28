// Package voice 让 MofuBot 用语音说话和唱歌。
package voice

import (
	"context"
	"encoding/json"
	"log/slog"
	mathrand "math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/cover"
	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/models"
	"github.com/VOD-Studio/mofubot/internal/mood"
	"github.com/VOD-Studio/mofubot/internal/persona"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/internal/songbook"
	"github.com/VOD-Studio/mofubot/protocol"
)

// maxSpeech 约合一分钟；轻量化哼唱与短句清唱限制为短句范围，完整带伴奏歌曲交由歌曲模型或翻唱处理。
const (
	maxSpeech    = 300
	maxHum       = 48
	maxShortSing = 120
	keepTraces   = 50
)

// Service 作为扩展提供说话和唱歌的工具。
type Service struct {
	Models   *models.Service
	Settings *settings.Service
	Quota    *models.Quota
	Songs    *songbook.Service
	Moods    *mood.Service
	Director assistant.VoiceDirector
	// Covers 翻唱网站提供的歌，需要在开始服务之前设置。
	Covers *cover.Service
	// OnTrace 在每次构造语音演绎方向后收到脱敏诊断记录，供管理端或测试观测。
	OnTrace func(VoiceTrace)

	cues    cueLimiter
	now     func() time.Time
	traceMu sync.Mutex
	traces  []VoiceTrace
}

// Traces 返回指定站点最近的脱敏语音演绎记录（新到旧）；siteID 为空时返回全部站点。
func (s *Service) Traces(siteID string) []VoiceTrace {
	s.traceMu.Lock()
	defer s.traceMu.Unlock()
	out := make([]VoiceTrace, 0, len(s.traces))
	for _, tr := range slices.Backward(s.traces) {
		if siteID == "" || tr.SiteID == siteID {
			out = append(out, tr)
		}
	}
	return out
}

func (s *Service) recordTrace(private bool, tr VoiceTrace) {
	if !private {
		s.traceMu.Lock()
		s.traces = append(s.traces, tr)
		if len(s.traces) > keepTraces {
			s.traces = slices.Clone(s.traces[len(s.traces)-keepTraces:])
		}
		s.traceMu.Unlock()
	}
	if s.OnTrace != nil {
		s.OnTrace(tr)
	}
}

var _ assistant.Extension = (*Service)(nil)

var (
	// wantsVoice 匹配可能想听它声音的话。
	wantsVoice = regexp.MustCompile(`语音|声音|[说念读讲喊叫]|(?i:voice)|声|読んで`)
	// heartfelt 匹配说出来比打字更有感觉的场合，这时不看概率。
	heartfelt = regexp.MustCompile(`问好|问候|打(个|声)?招呼|早安|早上好|午安|晚安|晚上好|叫醒|起床|喊(大家|人|他|她)|生日快乐|新年快乐|加油|鼓励|安慰|哄|难过|想哭|想你|撒娇|夸夸|(?i:good ?(morning|night))|おはよう|おやすみ`)
	// posted 匹配用文字假装发了语音的写法。
	posted = regexp.MustCompile(`[（(\[［【]\s*(发送?了)?(一?[段条])?(语音|歌声|音频)[^）)\]］】]{0,12}[）)\]］】]`)
	// unspeakable 匹配念不出来的内容。
	unspeakable = regexp.MustCompile("```|https?://|[{}<>;=]{2}|\\w+\\(\\w*\\)")
)

// speaker 念或清唱一段话并放进这次的发言，返回给模型的说明。
type speaker func(ctx context.Context, text, performance string) (string, error)

// Tools 实现 assistant.Extension。
func (s *Service) Tools(ctx context.Context, t assistant.Scope) []assistant.Tool {
	if t.AddVoice == nil {
		return nil
	}
	// 念和唱共用一条语音，每次最多一条。
	var used atomic.Bool
	add := t.AddVoice
	t.AddVoice = func(text, mime string, data []byte) {
		used.Store(true)
		add(text, mime, data)
	}
	once := func(tool assistant.Tool) assistant.Tool {
		run := tool.Run
		tool.Run = func(ctx context.Context, args json.RawMessage) (string, error) {
			if used.Load() {
				return "", failure("这次已经发过一条语音")
			}
			return run(ctx, args)
		}
		return tool
	}
	var tools []assistant.Tool
	var say speaker
	if s.Models.Ready(ctx, models.TaskSpeech) {
		say = func(ctx context.Context, text, performance string) (string, error) {
			return s.speak(ctx, t, text, mood.TurnEmotion{}, performance)
		}
		tools = append(tools, once(assistant.Tool{
			Name: "mofu_say", Title: "发语音", Icon: protocol.IconVoice, Last: true, Commits: true, Hint: wantsVoice, Claim: posted, Settles: true, Alone: true, Regret: "语音发不出来，先打字",
			Description: "发一条说话或即兴轻唱的语音，每次最多一条。对方想听你的声音、让你读一段话，或者打招呼、道早晚安、喊人、安慰、撒娇、起哄这类说出来更有感觉的话时使用，不用等对方开口要；当前情况提示适合时也用。其余时候打字。请按此刻的情绪自然填入 emotion、tone 与 cue（如轻笑 chuckle、笑 laugh、叹气 sigh、耳语 whisper、打哈欠 yawn 等声音细节）。随口轻哼或用本音清唱短句时，把 performance 设为 hum（≤48字）或 short_sing（≤120字）；唱完整带伴奏歌曲或翻唱用 mofu_sing。代码、链接和长篇内容念不出来，一律打字。发完这次就说完了，还有别的事要办就先办完再发。",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"text":{"type":"string","description":"要说出口或轻唱的话。普通说话一两句就好，最多 300 字；hum 最多 48 字；short_sing 最多 120 字。只写能念出来的内容，不要表情符号、链接、括号标签和动作描写"},"performance":{"type":"string","enum":["speech","hum","short_sing"],"description":"可选：speech（默认正常说话）、hum（随口轻哼几声，≤48字）、short_sing（用自己原音清唱几句短词，≤120字）"},"emotion":{"type":"string","description":"可选：说这句话时此刻的简短情绪感受（例如“被夸得有点不好意思又开心”），不超过 24 字"},"tone":{"type":"string","enum":["bright","warm","gentle","shy","teasing","sleepy","sad","annoyed","comforting","surprised"],"description":"可选：本次语气倾向"},"cue":{"type":"string","enum":["laugh","chuckle","giggle","sigh","whisper","pause","inhale","exhale","gasp","cough","sniff","clear_throat","yawn","sneeze","snort"],"description":"可选：贴合当前情绪或状态的声音细节（例如轻笑 chuckle、大笑 laugh、窃笑 giggle、叹气 sigh、耳语 whisper、惊呼 gasp、清嗓 clear_throat、打哈欠 yawn、吸鼻子 sniff、轻咳 cough）"}},"required":["text"]}`),
			Run: func(ctx context.Context, args json.RawMessage) (string, error) {
				var in struct {
					Text        string `json:"text"`
					Performance string `json:"performance"`
					Emotion     string `json:"emotion"`
					Tone        string `json:"tone"`
					Cue         string `json:"cue"`
				}
				text := ""
				if json.Unmarshal(args, &in) == nil {
					text = strings.TrimSpace(in.Text)
				}
				perf := strings.ToLower(strings.TrimSpace(in.Performance))
				switch perf {
				case "", "speech":
					perf = ""
					if n := len([]rune(text)); n == 0 || n > maxSpeech {
						return "", failure("text 需要 1 到 300 字")
					}
				case "hum":
					if n := len([]rune(text)); n == 0 || n > maxHum {
						return "", failure("轻哼内容需要 1 到 48 字，完整歌曲请改用 mofu_sing")
					}
				case "short_sing":
					if n := len([]rune(text)); n == 0 || n > maxShortSing {
						return "", failure("短句清唱需要 1 到 120 字，完整歌曲请改用 mofu_sing")
					}
				default:
					return "", failure("performance 只能是 speech、hum 或 short_sing")
				}
				if unspeakable.MatchString(text) {
					return "", failure("代码和链接念不出来，改成打字发出去")
				}
				turn := mood.TurnEmotion{
					Feeling: strings.TrimSpace(in.Emotion),
					Tone:    strings.TrimSpace(in.Tone),
					Cue:     strings.TrimSpace(in.Cue),
				}
				if t.RecordEmotion != nil && (turn.Feeling != "" || turn.Tone != "" || turn.Cue != "") {
					t.RecordEmotion(turn.Feeling, turn.Tone, turn.Cue)
				}
				return s.speak(ctx, t, text, turn, perf)
			},
		}))
	}
	list, err := s.Songs.For(ctx, t.Persona.ID)
	if err != nil {
		slog.Warn("读取歌单失败", "site", t.SiteID, "error", err)
	}
	songs, orders := s.Models.Ready(ctx, models.TaskSong), t.RoomID != "" && s.Covers.Takes(ctx, t.SiteID)
	if songs || orders || say != nil || len(list) > 0 {
		return append(tools, once(s.sing(t, say, list, songs, orders)))
	}
	// 发不出声音时仍然核对，免得它说已经唱过了。
	return append(tools, assistant.Tool{
		Name: "mofu_sing", Title: "唱歌或发语音", Quiet: true, Claim: posted, Settles: true, Regret: "我现在还发不了语音", Missing: "管理员还没有配置语音合成的模型",
		Hint: wantsSinging, Description: "唱歌、发语音，对方能听到声音。", Parameters: json.RawMessage(`{"type":"object"}`),
	})
}

func (s *Service) speak(ctx context.Context, t assistant.Scope, text string, turn mood.TurnEmotion, performance string) (string, error) {
	config, err := s.Settings.Get(ctx, t.SiteID)
	if err != nil {
		return "", err
	}
	// 先剥离不可信来源混入的音频控制标签，确保正文干净且不向记录/记忆泄漏。
	cleanText := llm.SanitizeSpeechText(text)
	if cleanText == "" {
		return "", failure("text 需要 1 到 300 字")
	}
	if settings.Blocked(text, config.Chat.BlockedWords) || settings.Blocked(cleanText, config.Chat.BlockedWords) {
		return "", failure("内容含有不能发送的词")
	}
	// 轻量化哼唱/短句清唱先探测当前语音模型与语言是否支持，不支持时诚实反馈，绝不假装已经唱过。
	if performance == "hum" || performance == "short_sing" {
		lang := llm.DetectSpeechLanguage(cleanText, t.Lang)
		if !s.Models.SupportsSpeechPerformance(ctx, performance, lang) {
			return "", failure("当前语音模型或语言不支持轻量化哼唱或短句清唱；唱完整歌曲请改用 mofu_sing，否则如实说明现在唱不了")
		}
	}
	release, ok, err := s.Quota.Reserve(ctx, t.SiteID, models.TaskSpeech, config.Limits.Voices, config.Today())
	if err != nil {
		return "", err
	}
	if !ok {
		return "", failure("今天的语音次数已经用完，改成打字")
	}
	defer release()
	dir, trace := s.buildDirection(ctx, t, cleanText, turn, performance)
	private := t.Direct || (!t.Room && !t.Comments)
	s.recordTrace(private, trace)
	timbre := Of(t.Persona)
	timbre.Direction = &dir
	sound, err := s.Models.Speak(ctx, models.Call{Task: models.TaskSpeech, SiteID: t.SiteID}, cleanText, timbre)
	if err != nil {
		slog.Warn("合成语音失败", "site", t.SiteID, "error", err)
		if performance == "hum" || performance == "short_sing" {
			return "", &assistant.ToolError{Status: "error", Message: "这次没唱出来，不要假装已经唱过；可以改用 mofu_sing 或如实说明", Cause: err}
		}
		return "", &assistant.ToolError{Status: "error", Message: "现在说不出话，改成打字", Cause: err}
	}
	// 写入聊天记录与历史的正文始终是 cleanText，绝不泄漏任何音频控制标签。
	t.AddVoice(cleanText, sound.MIME, sound.Data)
	// 同时调用了别的工具时模型还会接着写。
	if performance == "hum" {
		return "哼唱语音会发出去。没有别的要说就只输出 [语音]，不要把词再打一遍", nil
	}
	if performance == "short_sing" {
		return "清唱语音会发出去。没有别的要说就只输出 [语音]，不要把歌词再打一遍", nil
	}
	return "语音会发出去。没有别的要说就只输出 [语音]，不要把说过的话再打一遍", nil
}

// Of 返回人设的声线。
func Of(p persona.Persona) models.Timbre {
	hints := map[string]string{}
	for _, h := range slices.Backward(p.VoiceHints) {
		hints[h.Kind] = h.Voice
	}
	return models.Timbre{Voices: p.VoiceIDs, Hints: hints, Like: llm.LikenessOf(p.Name, p.Voice, p.Identity), Manner: strings.TrimSpace(p.Voice)}
}

// maxSample 限制试听的长度，语音按字数收费。
const maxSample = 60

// Sample 返回试听时说的话。
func Sample(p persona.Persona) string {
	text := []rune(strings.TrimSpace(p.Greeting))
	if len(text) == 0 {
		return "你好呀，今天想聊点什么？"
	}
	return string(text[:min(len(text), maxSample)])
}

func failure(message string) error { return &assistant.ToolError{Status: "error", Message: message} }

// Context 实现 assistant.Extension，按人设的概率与当前角色状态倍率提示这次可以用语音说。
func (s *Service) Context(ctx context.Context, t assistant.Scope) string {
	chance := t.Persona.Talkative()
	if t.VoiceBias > 0 {
		chance = min(max(chance*t.VoiceBias, 0), 1)
	}
	if t.AddVoice == nil || chance <= 0 || unspeakable.MatchString(t.Text) || !s.Models.Ready(ctx, models.TaskSpeech) {
		return ""
	}
	if !heartfelt.MatchString(t.Text) && mathrand.Float64() >= chance { // #nosec G404 -- 不涉及安全
		return ""
	}
	return "这次适合用语音：要说的是一两句能念出来的话时，用 mofu_say 说出来，并按情绪填好 emotion、tone 和合适的小声细节 cue（不要再打一遍字）。轻哼或短句清唱可用 mofu_say 的 hum/short_sing；完整歌曲用 mofu_sing；资料、链接、代码、图片一律打字。"
}

// After 实现 assistant.Extension。
func (s *Service) After(context.Context, assistant.Scope, string) {}
