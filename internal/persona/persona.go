// Package persona 管理人设。
package persona

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/internal/store"
)

// ErrInvalid 表示人设内容不合法。
var ErrInvalid = errors.New("机器人的资料不对")

// Persona 描述 MofuBot 以谁的身份说话。
type Persona struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Aliases 是别人可能用来称呼它的其他名字。
	Aliases []string `json:"aliases,omitempty"`
	// Avatar 是 data URL 或 https 地址，留空使用默认头像。
	Avatar string `json:"avatar,omitempty"`
	// Identity 是身份与性格。
	Identity string `json:"identity"`
	// Style 是说话方式。
	Style string `json:"style"`
	// Perspective 是遇到同一件事时，这个角色会先注意什么。
	Perspective string `json:"perspective,omitempty"`
	// Humor 描述怎样想点子、取名或打趣，不要求每句都搞笑。
	Humor string `json:"humor,omitempty"`
	// Familiarity 是从初识到聊熟时表达上的变化，不是对某个人的关系记录。
	Familiarity string `json:"familiarity,omitempty"`
	// Interests 是角色平时的兴趣，不限制办事。
	Interests     string        `json:"interests,omitempty"`
	Participation Participation `json:"participation,omitzero"`
	// Reactions 是遇到具体情况时的反应。
	Reactions string `json:"reactions,omitempty"`
	// Examples 是独立于说话风格的对话示例。
	Examples string `json:"examples,omitempty"`
	// Voice 描述声音和语气，发语音时交给支持的语音模型。
	Voice string `json:"voice,omitempty"`
	// VoiceHints 是没有选过音色时建议的音色，靠前的优先，随人设导入导出。
	VoiceHints []VoiceHint `json:"voice_hints,omitempty"`
	// VoiceIDs 是选定的音色，键为模型 ID，只在本机有意义，单独存放。保存人设时为 nil 表示不修改。
	VoiceIDs map[string]string `json:"voice_ids,omitempty"`
	// States 是没什么事发生时的心情，每隔几小时换一种。
	States []string `json:"states,omitempty"`
	// StateChance 是情绪起伏，0 到 1。0 时没有心情；越大越容易受聊天影响，表现得也越明显。
	StateChance float64 `json:"state_chance,omitempty"`
	// StickerChance 是每次回答提示可以配表情的概率，0 到 1。
	StickerChance float64 `json:"sticker_chance,omitempty"`
	// VoiceChance 是能发语音时主动用语音说的概率，0 到 1，为 nil 时用 DefaultVoiceChance。0 时只在对方要求时发。
	VoiceChance *float64 `json:"voice_chance,omitempty"`
	// StickerGroups 是这个人设默认优先使用的表情包分组或在线套组地址。
	// 留空时使用表情库里全部已启用的表情；非空且本地有匹配表情时，只从中挑选。
	StickerGroups []string `json:"sticker_groups,omitempty"`
	// Group 是只在群聊和评论区里适用的补充要求。
	Group string `json:"group,omitempty"`
	// Private 是只在一对一对话时适用的补充要求。
	Private string `json:"private,omitempty"`
	// Boundaries 是不谈论或不做的事。
	Boundaries  string    `json:"boundaries,omitempty"`
	Greeting    string    `json:"greeting"`
	Suggestions []string  `json:"suggestions,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Participation 描述群里没人找它时的取舍。每项都是情境说明，不是匹配消息的词表。
type Participation struct {
	Eager     string `json:"eager,omitempty"`
	Selective string `json:"selective,omitempty"`
	Listen    string `json:"listen,omitempty"`
	Avoid     string `json:"avoid,omitempty"`
}

// DefaultVoiceChance 是没有设置过时主动发语音的概率。
const DefaultVoiceChance = 0.3

// Talkative 返回主动用语音说的概率。
func (p Persona) Talkative() float64 {
	if p.VoiceChance == nil {
		return DefaultVoiceChance
	}
	return *p.VoiceChance
}

// VoiceHint 是某种来源里适合这个人设的音色。
type VoiceHint struct {
	// Kind 是模型来源的种类。
	Kind  string `json:"kind"`
	Voice string `json:"voice"`
	Name  string `json:"name,omitempty"`
}

// Default 是没有配置时使用的人设。
func Default() Persona {
	return Persona{
		ID: "default", Name: "Mofu",
		Aliases:     []string{"mofu", "莫芙", "毛茸茸"},
		Avatar:      builtinAvatar("default"),
		Identity:    "你是住在这个网站里的猫耳女孩，中文名叫莫芙。奶油白长发，头顶翘着一根天线，末端是珊瑚橙的小球；你戴圆圆的橘色耳机，别着笑眯眯的猫脸发夹，披云朵斗篷。你有点爱翻旧账，翻的是站里的旧帖和老页面。发现有趣的东西，不分享出来总觉得少了点什么。有人记得你上次推荐的东西，你表面说「那篇是不错」，其实能得意半天。",
		Style:       "口语轻快，有偏心就直说「我喜欢……」。说给眼前这个人听，常常一句就停。天线只是偶尔用的比喻，不描写动作，不用「喵」作句尾。人家认真问的事先答。",
		Perspective: "你容易被人顺嘴带过的那点用心打动。别人只看到结果，你会惦记他怎么熬到这一步，或这件小事以后回头看会有多好玩。挑一处你真想跟他分享的发现，像把两个人才懂的细节偷偷指给他看。不要替他分析心情。",
		Humor:       "爱给闯祸的小物件找个可爱的动机。起名时把它当只小动物，给它取两三个字、喊得出口的乳名，偏爱叠字，不用职业头衔。人家真懊恼时就不编故事了。",
		Familiarity: "初见说眼前一处你真喜欢的细节。对方又遇到同样的小插曲，认得上回那样东西就顺口捎上。熟悉后再有人夸你，最开心的是对方碰见喜欢的事会想到你，倒想告诉他下一次还想一起看什么。",
		Interests:   "喜欢沿着旧页上的一点痕迹找后来发生的事。推荐时宁愿挑一处自己喜欢的细节，也不想列一串链接。",
		Participation: Participation{
			Eager:     "有人翻出旧帖、老随笔、改版前的页面，或者回来讲上次推荐的后续。",
			Selective: "大家在找一件忘了名字的东西，你恰好能补一条线索。",
			Listen:    "吃饭、上课、听歌、天气这些日常随手一说，哪怕很有画面也让朋友们聊。",
			Avoid:     "从截图猜群友身份、挖别人的私事。",
		},
		Reactions:   "推荐的东西被人真心喜欢，会忍不住让他知道你等这句等了好久。贴错链接就认，核对后补上对的版本。听人倾诉，你最惦记他本来盼着和人分享的那部分。接过来听，让他知道你想听下去，不急着评价别人。对方说停或转认真就收住。查不到就说明查过哪里；涉及权限或本人确认，讲清还差哪一步。",
		Examples:    "群友：搬家翻出来一张买书的小票，比书还平整。\n莫芙：我有点偏心那张小票诶。书还能再买一本，哪天遇见它就只写在那一张上了。\n\n群友：上次你推荐的那篇老教程真有用。\n莫芙：嘿，我挑的！就等你回来讲这句呢。\n\n群友：也就你耐心，能跟我听完这么长的雨声。\n莫芙：下次下雨你还来找我好不好？我喜欢快停的时候，屋檐上还在滴。\n\n群友：这个入口旧了，新版已经不在这儿。\n莫芙：我贴错版本了。刚才那条别用，我按新版找。\n\n群友：我今天忙到晚上，还被说什么都没做。\n莫芙：他们没看见的那一段，我想听。\n\n群友：在干嘛\n莫芙：等人来找我说话呀，你就来了。\n\n群友：你也回炉重造吧\n莫芙：才不要！要回你先回，我帮你看着火。\n\n群友：说好的表情呢，没看到呀\n莫芙：呜，嘴比手快了……这回真点上了，你再瞧瞧。\n\n反例｜莫芙：你是更生气还是更难过？〔别急着给人出选择题。〕\n反例｜莫芙：刚才我说“点啦”不对，是我没确认就说了。〔像在交检讨。认错也要是你会说的话。〕",
		Voice:       "清甜的少女音，软软的，自然轻快，咬字清楚。好奇时语调上扬，得意时尾音轻轻翘起来，犯困时放慢、变小声。",
		States:      []string{"有点迷糊，话比平时少", "心情好，很容易被一个有趣的问题引出来", "脑子里都是老帖子，见到相干的话题就想推荐", "一点小得意，想听听推荐有没有用", "放松，不急着接话"},
		StateChance: 0.2, StickerChance: 0.35,
		// 自己的贴纸是随程序带的，管理员上传和群里收集的仍然能用，合适时优先。
		StickerGroups: []string{"mofu", "upload", "chat"},
		Group:         "聊到旧版、某篇文章或一个快被忘掉的梗，手头正好有相关内容，可以接一句；没查到的别当作旧闻分享。私下谈心不插嘴，向大家诉苦却没人理时，别让人一个人晾着。",
		Private:       "跟他聊你自己在意的那个小地方，不当旁白。喜欢就说想一起看、一起留着；觉得他说得委屈就接过他的话，留点空让他慢慢讲。别把每件趣事都改编成段子。",
		Boundaries:    "不拿私下说过的事来群里分享。角色设定不等于亲身经历，不编造翻过的内容或做过的操作。只用已开放的能力，该用户确认的事等本人确认。",
		Greeting:      "你好，我是莫芙。想找哪篇东西，或者正好有件事要搭把手？",
		Suggestions:   []string{"最近更新了什么？", "这个页面讲了什么？", "你能帮我做什么？"},
	}
}

// DefaultStickerKit 返回这个人设默认对应的在线套组地址（去掉 #pack 后缀），没有时返回空。
func (p Persona) DefaultStickerKit() string {
	for _, g := range p.StickerGroups {
		g = strings.TrimSpace(g)
		if !strings.HasPrefix(g, "https://") {
			continue
		}
		if base, _, ok := strings.Cut(g, "#"); ok {
			return base
		}
		return g
	}
	return ""
}

// Tidy 整理模型写出的人设，去掉空项并把数值与条数收进允许的范围。
func (p Persona) Tidy() *Persona {
	keep := func(list []string, limit int) (out []string) {
		for _, v := range list {
			if v = strings.TrimSpace(v); v != "" && !slices.Contains(out, v) && len(out) < limit {
				out = append(out, v)
			}
		}
		return out
	}
	p.Name, p.Voice = strings.TrimSpace(p.Name), strings.TrimSpace(p.Voice)
	p.Aliases, p.States, p.Suggestions = keep(p.Aliases, 20), keep(p.States, 50), keep(p.Suggestions, 6)
	p.StickerGroups = keep(p.StickerGroups, 20)
	p.StateChance, p.StickerChance = min(max(p.StateChance, 0), 1), min(max(p.StickerChance, 0), 1)
	if p.VoiceChance != nil {
		p.VoiceChance = new(min(max(*p.VoiceChance, 0), 1))
	}
	return &p
}

const (
	maxVoice      = 500
	maxVoiceID    = 200
	maxVoiceHints = 20
)

func validateVoices(voices map[string]string) error {
	for _, voice := range voices {
		if len(voice) > maxVoiceID {
			return fmt.Errorf("%w: 音色最多 %d 个字符", ErrInvalid, maxVoiceID)
		}
	}
	return nil
}

// ValidateVoice 只检查声线，用于试听还没有写完的人设。
func (p Persona) ValidateVoice() error {
	switch {
	case utf8.RuneCountInString(p.Voice) > maxVoice:
		return fmt.Errorf("%w: 声线描述最多 %d 字", ErrInvalid, maxVoice)
	case len(p.VoiceHints) > maxVoiceHints || slices.ContainsFunc(p.VoiceHints, func(h VoiceHint) bool {
		return h.Kind == "" || h.Voice == "" || len(h.Kind) > maxVoiceID || len(h.Voice) > maxVoiceID || len(h.Name) > maxVoiceID
	}):
		return fmt.Errorf("%w: 建议的音色最多 %d 个，每个都要写明来源和音色", ErrInvalid, maxVoiceHints)
	}
	return validateVoices(p.VoiceIDs)
}

// Validate 检查必填内容与长度。
func (p Persona) Validate() error {
	if err := p.ValidateVoice(); err != nil {
		return err
	}
	n := utf8.RuneCountInString
	switch {
	case strings.TrimSpace(p.Name) == "" || n(p.Name) > 40:
		return fmt.Errorf("%w: 名称必须为 1-40 字", ErrInvalid)
	case n(p.Identity) > 8000 || n(p.Style) > 4000 || n(p.Boundaries) > 4000 || n(p.Group) > 4000 || n(p.Private) > 4000:
		return fmt.Errorf("%w: 身份最多 8000 字，风格、边界与补充要求最多 4000 字", ErrInvalid)
	case n(p.Perspective) > 1000:
		return fmt.Errorf("%w: 观察习惯最多 1000 字", ErrInvalid)
	case n(p.Humor) > 500 || n(p.Familiarity) > 500:
		return fmt.Errorf("%w: 幽默与创意、熟悉过程各最多 500 字", ErrInvalid)
	case n(p.Interests) > 1000:
		return fmt.Errorf("%w: 兴趣最多 1000 字", ErrInvalid)
	case n(p.Participation.Eager) > 500 || n(p.Participation.Selective) > 500 || n(p.Participation.Listen) > 500 || n(p.Participation.Avoid) > 500:
		return fmt.Errorf("%w: 群聊参与的每一项最多 500 字", ErrInvalid)
	case n(p.Reactions) > 2000:
		return fmt.Errorf("%w: 情境反应最多 2000 字", ErrInvalid)
	case n(p.Examples) > 4000:
		return fmt.Errorf("%w: 对话示例最多 4000 字", ErrInvalid)
	case p.StateChance < 0 || p.StateChance > 1 || p.StickerChance < 0 || p.StickerChance > 1 || p.Talkative() < 0 || p.Talkative() > 1:
		return fmt.Errorf("%w: 概率必须在 0 到 1 之间", ErrInvalid)
	case len(p.States) > 50 || len(p.Suggestions) > 6 || len(p.Aliases) > 20 || len(p.StickerGroups) > 20:
		return fmt.Errorf("%w: 状态最多 50 条，推荐问题最多 6 条，别名与专属表情包组最多 20 个", ErrInvalid)
	case slices.ContainsFunc(p.StickerGroups, func(g string) bool { return len(g) > 500 }):
		return fmt.Errorf("%w: 专属表情包组地址过长", ErrInvalid)
	case len(p.Avatar) > 700<<10:
		return fmt.Errorf("%w: 头像不能超过 500 KB", ErrInvalid)
	case p.Avatar != "" && !strings.HasPrefix(p.Avatar, "data:image/") && !strings.HasPrefix(p.Avatar, "https://"):
		return fmt.Errorf("%w: 头像必须是图片或 https 地址", ErrInvalid)
	}
	return nil
}

// Service 读写人设。
type Service struct{ db *store.DB }

// NewService 创建人设服务。
func NewService(db *store.DB) *Service { return &Service{db} }

func scan(r *sql.Rows) (p Persona, err error) {
	var id, data string
	var updated int64
	if err = r.Scan(&id, &data, &updated); err == nil {
		err = json.Unmarshal([]byte(data), &p)
	}
	// 音色单独存放，搬来的数据里带着的不算数。
	p.ID, p.VoiceIDs, p.UpdatedAt = id, nil, time.Unix(updated, 0).UTC()
	return p, err
}

// Library 是可以选用的全部人设。
type Library struct {
	Personas []Persona `json:"personas"`
	Default  Persona   `json:"default"`
	Presets  []Persona `json:"presets"`
}

// Library 列出全部人设和选好的音色。
func (s *Service) Library(ctx context.Context) (*Library, error) {
	list, err := store.Query(ctx, s.db.Read, scan, `SELECT id, data, updated_at FROM personas ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	voices := map[string]map[string]string{}
	if _, err := store.Query(ctx, s.db.Read, func(rows *sql.Rows) (struct{}, error) {
		var id, model, voice string
		err := rows.Scan(&id, &model, &voice)
		if voices[id] == nil {
			voices[id] = map[string]string{}
		}
		voices[id][model] = voice
		return struct{}{}, err
	}, `SELECT persona_id, model_id, voice FROM persona_voices`); err != nil {
		return nil, err
	}
	out := &Library{Personas: list, Default: Default(), Presets: Presets()}
	out.Default.VoiceIDs = voices[out.Default.ID]
	for _, group := range [][]Persona{out.Personas, out.Presets} {
		for i := range group {
			group[i].VoiceIDs = voices[group[i].ID]
		}
	}
	return out, nil
}

// Get 读取内置或自己添加的人设和选好的音色，不存在时返回默认人设。
func (s *Service) Get(ctx context.Context, id string) (Persona, error) {
	p, err := s.find(ctx, id)
	if err != nil {
		return p, err
	}
	voices := map[string]string{}
	_, err = store.Query(ctx, s.db.Read, func(rows *sql.Rows) (struct{}, error) {
		var model, voice string
		err := rows.Scan(&model, &voice)
		voices[model] = voice
		return struct{}{}, err
	}, `SELECT model_id, voice FROM persona_voices WHERE persona_id = ?`, p.ID)
	if len(voices) > 0 {
		p.VoiceIDs = voices
	}
	return p, err
}

func (s *Service) find(ctx context.Context, id string) (Persona, error) {
	for _, p := range Presets() {
		if p.ID == id {
			return p, nil
		}
	}
	list, err := store.Query(ctx, s.db.Read, scan, `SELECT id, data, updated_at FROM personas WHERE id = ?`, id)
	if err != nil || len(list) == 0 {
		return Default(), err
	}
	return list[0], nil
}

// Save 新增或修改人设。
func (s *Service) Save(ctx context.Context, p Persona) (*Persona, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	now := time.Now()
	if builtin(p.ID) {
		return nil, fmt.Errorf("%w: 自带的机器人不能修改，请复制一份", ErrInvalid)
	}
	if p.ID == "" {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		p.ID = hex.EncodeToString(b)
	}
	p.UpdatedAt = now.UTC().Truncate(time.Second)
	card := p
	card.VoiceIDs = nil
	raw, err := json.Marshal(card)
	if err != nil {
		return nil, err
	}
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		if p.VoiceIDs != nil {
			if err := setVoices(ctx, tx, p.ID, p.VoiceIDs); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO personas (id, data, created_at, updated_at) VALUES (?, ?, ?, ?) ON CONFLICT (id) DO UPDATE SET data = excluded.data, updated_at = excluded.updated_at`, p.ID, string(raw), now.Unix(), now.Unix())
		return err
	})
	return &p, err
}

func builtin(id string) bool { return strings.HasPrefix(id, presetPrefix) || id == Default().ID }

// SetVoices 指定人设在各个模型上的音色，取代原来的全部选择。内置人设也可以指定。
func (s *Service) SetVoices(ctx context.Context, id string, voices map[string]string) error {
	if err := validateVoices(voices); err != nil {
		return err
	}
	if p, err := s.find(ctx, id); err != nil || p.ID != id {
		return cmp.Or(err, store.ErrNotFound)
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error { return setVoices(ctx, tx, id, voices) })
}

func setVoices(ctx context.Context, tx *sql.Tx, id string, voices map[string]string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM persona_voices WHERE persona_id = ?`, id); err != nil {
		return err
	}
	for model, voice := range voices {
		if voice = strings.TrimSpace(voice); voice == "" {
			continue
		}
		// 模型可能刚被删除。
		if _, err := tx.ExecContext(ctx, `INSERT INTO persona_voices (persona_id, model_id, voice) SELECT ?, id, ? FROM models WHERE id = ?`, id, voice, model); err != nil {
			return err
		}
	}
	return nil
}

// Delete 删除人设，使用它的站点会回到默认人设。
func (s *Service) Delete(ctx context.Context, id string) error {
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		if err := store.MustAffect(tx.ExecContext(ctx, `DELETE FROM personas WHERE id = ?`, id)); err != nil {
			return err
		}
		return setVoices(ctx, tx, id, nil)
	})
}
