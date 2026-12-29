package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/outbound"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	// tapMark 开头的按钮是插件的，点了以后按钮留着，由插件决定怎么处理。
	tapMark    = "p/"
	tapTimeout = 10 * time.Second
	// keepManagers 是群管理员的名单留多久。有变化时 Telegram 会告诉群管理员机器人，名单马上作废。
	keepManagers = 10 * time.Minute
	// maxFetch 是 Bot API 允许机器人下载的大小。
	maxFetch = 20 << 20
	// 少于 30 秒或多于 366 天，Telegram 都当作一直，所以留出余量。
	minPunish = time.Minute
	maxPunish = 365 * 24 * time.Hour
)

var _ community = (*telegram)(nil)

// tgMember 是一个人在群里的情况。
type tgMember struct {
	Status string `json:"status"`
	User   tgUser `json:"user"`
	// Member 只在 status 为 restricted 时有，被限制发言的人也可能已经离开。
	Member   bool `json:"is_member"`
	Delete   bool `json:"can_delete_messages"`
	Restrict bool `json:"can_restrict_members"`
}

func (m tgMember) manages() bool { return m.Status == "creator" || m.Status == "administrator" }
func (m tgMember) in() bool {
	return m.manages() || m.Status == "member" || m.Status == "restricted" && m.Member
}

// tgRefusal 是 Telegram 拒绝了一个请求。
type tgRefusal struct{ reason string }

func (e tgRefusal) Error() string        { return "Telegram：" + e.explain() }
func (e tgRefusal) Is(target error) bool { return target == ErrRefused }

var tgReasons = []struct{ mark, say string }{
	{"not enough rights", "机器人不是群管理员，或没有这项权限"},
	{"chat_admin_required", "机器人不是群管理员，或没有这项权限"},
	{"need administrator rights", "机器人不是群管理员，或没有这项权限"},
	{"user is an administrator", "对方是群管理员"},
	{"can't remove chat owner", "对方是群主"},
	{"only for supergroups", "普通群做不了，要先升级成超级群"},
	{"message can't be deleted", "这条消息删不了，可能已经超过 48 小时，或机器人没有删消息的权限"},
	{"can't initiate conversation", "对方没有找机器人说过话，私信发不过去"},
	{"bot was blocked by the user", "对方屏蔽了机器人"},
	{"user is deactivated", "对方的账号已经注销"},
	{"chat not found", "找不到这个聊天室或这个人，对方可能没有找机器人说过话"},
	{"file is too big", "文件超过 20 MB"},
	{"message is not modified", "消息没有变化"},
	{"message to delete not found", "消息已不存在"},
	{"not a member", "机器人不在这个群里"},
	{"was kicked", "机器人被移出群组"},
	{"chat_write_forbidden", "机器人不能在这里发消息"},
	{"message thread not found", "找不到这个话题"},
	{"topic_closed", "话题已关闭"},
	{tgMediaRefused, "不支持这个附件格式"},
}

// 不引用代理或平台返回的原文，错误链、告警、日志只接收已知短语或状态码。
func tgReason(code int, detail string) string {
	text := strings.ToLower(detail)
	for _, v := range tgReasons {
		if strings.Contains(text, v.mark) {
			return v.mark
		}
	}
	if code == http.StatusBadRequest && telegramBadMedia(text) {
		return tgMediaRefused
	}
	return fmt.Sprintf("Bot API %d", code)
}

func (e tgRefusal) explain() string {
	for _, v := range tgReasons {
		if e.reason == v.mark {
			return v.say
		}
	}
	return e.reason
}

func (e tgRefusal) says(mark string) bool { return strings.Contains(strings.ToLower(e.reason), mark) }

func (t *telegram) group(room string) string {
	chat, _, _ := strings.Cut(room, "/")
	return chat
}
func (t *telegram) private(person string) string { return person }

// direct 判断是不是私聊，群和频道的编号是负数。
func (t *telegram) direct(room string) bool { return !strings.HasPrefix(room, "-") }

func (u tgUser) person() plugin.ChatPerson {
	return plugin.ChatPerson{ID: strconv.FormatInt(u.ID, 10), Name: u.name(), Username: u.Username, Automated: u.IsBot}
}

func (t *telegram) self() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.me.ID
}

func (t *telegram) people(ctx context.Context, room, person string) ([]plugin.ChatPerson, error) {
	chat := t.group(room)
	me := t.self()
	if person == "" {
		var list []tgMember
		if err := t.call(ctx, "getChatAdministrators", map[string]string{"chat_id": chat}, &list); err != nil {
			return nil, err
		}
		out := []plugin.ChatPerson{}
		for _, m := range list {
			p := m.User.person()
			p.Manage, p.Self = true, m.User.ID == me
			out = append(out, p)
		}
		return out, nil
	}
	if !t.direct(person) {
		linked, err := t.linked(ctx, chat)
		if err != nil {
			return nil, err
		}
		return []plugin.ChatPerson{{ID: person, Manage: person == chat || person == linked}}, nil
	}
	var m tgMember
	if err := t.call(ctx, "getChatMember", map[string]string{"chat_id": chat, "user_id": person}, &m); err != nil {
		return nil, err
	}
	if !m.in() {
		return []plugin.ChatPerson{}, nil
	}
	p := m.User.person()
	p.ID, p.Manage, p.Self = person, m.manages(), m.User.ID == me
	return []plugin.ChatPerson{p}, nil
}

// linked 是群绑定的频道，没有时为空。
func (t *telegram) linked(ctx context.Context, chat string) (string, error) {
	var out struct {
		Linked int64 `json:"linked_chat_id"`
	}
	if err := t.call(ctx, "getChat", map[string]string{"chat_id": chat}, &out); err != nil || out.Linked == 0 {
		return "", err
	}
	return strconv.FormatInt(out.Linked, 10), nil
}

// tgManagers 是一个群的管理员名单。
type tgManagers struct {
	ids []string
	at  time.Time
}

func (t *telegram) manages(ctx context.Context, room, person string) (bool, error) {
	chat := t.group(room)
	if person == chat {
		return true, nil // 匿名的管理员以群的身份说话
	}
	t.mu.Lock()
	known, ok := t.managers[chat]
	t.mu.Unlock()
	if !ok || time.Since(known.at) > keepManagers {
		list, err := t.people(ctx, room, "")
		if err != nil {
			return false, err
		}
		known = tgManagers{at: time.Now()}
		for _, p := range list {
			known.ids = append(known.ids, p.ID)
		}
		t.mu.Lock()
		if t.managers == nil {
			t.managers = map[string]tgManagers{}
		}
		t.managers[chat] = known
		t.mu.Unlock()
	}
	return slices.Contains(known.ids, person), nil
}

func (t *telegram) rights(ctx context.Context, room string) (plugin.ChatRights, error) {
	var m tgMember
	err := t.call(ctx, "getChatMember", map[string]any{"chat_id": t.group(room), "user_id": strconv.FormatInt(t.self(), 10)}, &m)
	return plugin.ChatRights{Delete: m.manages() && m.Delete, Restrict: m.manages() && m.Restrict}, err
}

func (t *telegram) edit(ctx context.Context, id string, out outgoing) error {
	text, entities := out.entities()
	in := map[string]any{"chat_id": t.group(out.RoomID), "message_id": id, "text": text, "entities": entities, "reply_markup": keyboard(out.buttons)}
	if out.noPreview {
		in["link_preview_options"] = map[string]bool{"is_disabled": true}
	}
	var edited json.RawMessage
	err := t.call(ctx, "editMessageText", in, &edited)
	if e, ok := errors.AsType[tgRefusal](err); ok && e.says("message is not modified") {
		return nil
	}
	return err
}

func (t *telegram) erase(ctx context.Context, room string, ids []string) error {
	chat := t.group(room)
	var done bool
	if len(ids) > 1 {
		list := []int64{}
		for _, id := range ids {
			if n, err := strconv.ParseInt(id, 10, 64); err == nil {
				list = append(list, n)
			}
		}
		if err := t.call(ctx, "deleteMessages", map[string]any{"chat_id": chat, "message_ids": list}, &done); err == nil {
			return nil
		}
		// 其中一条删不了时可能一条都没删，下面逐条来。
	}
	var failed error
	for _, id := range ids {
		err := t.call(ctx, "deleteMessage", map[string]string{"chat_id": chat, "message_id": id}, &done)
		if e, ok := errors.AsType[tgRefusal](err); ok && e.says("message to delete not found") {
			err = nil
		}
		if failed == nil {
			failed = err
		}
	}
	return failed
}

// speech 是发言的各项权限，全部打开就是解除禁言。
var speech = []string{"can_send_messages", "can_send_audios", "can_send_documents", "can_send_photos", "can_send_videos", "can_send_video_notes", "can_send_voice_notes", "can_send_polls", "can_send_other_messages", "can_add_web_page_previews", "can_react_to_messages", "can_invite_users", "can_pin_messages", "can_change_info", "can_edit_tag", "can_manage_topics"}

func (t *telegram) punish(ctx context.Context, room, person, action string, seconds int64) (wipes bool, err error) {
	chat := t.group(room)
	super := strings.HasPrefix(chat, "-100")
	in := map[string]any{"chat_id": chat, "user_id": person}
	if seconds > 0 {
		in["until_date"] = time.Now().Add(min(max(time.Duration(min(seconds, int64(maxPunish/time.Second)))*time.Second, minPunish), maxPunish)).Unix()
	}
	var done bool
	if !t.direct(person) {
		// 以频道的身份说话的，只能封禁那个频道，而且没有期限。
		method := map[string]string{plugin.ModerateBan: "banChatSenderChat", plugin.ModerateUnban: "unbanChatSenderChat"}[action]
		if method == "" {
			return false, fmt.Errorf("%w：对方以频道的身份发言，只能封禁", ErrUnsupported)
		}
		return false, t.call(ctx, method, map[string]string{"chat_id": chat, "sender_chat_id": person}, &done)
	}
	switch action {
	case plugin.ModerateMute, plugin.ModerateUnmute:
		if !super {
			return false, fmt.Errorf("%w：普通群不能禁言，要先升级成超级群", ErrUnsupported)
		}
		allowed := map[string]bool{}
		for _, name := range speech {
			allowed[name] = action == plugin.ModerateUnmute
		}
		in["permissions"], in["use_independent_chat_permissions"] = allowed, true
		return false, t.callAPI(ctx, "restrictChatMember", in, &done, action == plugin.ModerateUnmute)
	case plugin.ModerateKick:
		if super { // 在群里时解除封禁就是移出去，不删他说过的话，也还能再进来
			return false, t.call(ctx, "unbanChatMember", map[string]string{"chat_id": chat, "user_id": person}, &done)
		}
		return false, t.call(ctx, "banChatMember", map[string]string{"chat_id": chat, "user_id": person}, &done)
	case plugin.ModerateBan:
		return super, t.call(ctx, "banChatMember", in, &done)
	case plugin.ModerateUnban:
		if !super {
			return false, fmt.Errorf("%w：普通群没有封禁，直接把人拉回来就行", ErrUnsupported)
		}
		return false, t.callAPI(ctx, "unbanChatMember", map[string]any{"chat_id": chat, "user_id": person, "only_if_banned": true}, &done, true)
	}
	return false, fmt.Errorf("%w: 不认识的动作 %q", ErrInvalid, action)
}

func (t *telegram) fetch(ctx context.Context, ref string, w io.Writer) error {
	var info struct {
		Path string `json:"file_path"`
		Size int64  `json:"file_size"`
	}
	if err := t.call(ctx, "getFile", map[string]string{"file_id": ref}, &info); err != nil {
		if e, ok := errors.AsType[tgRefusal](err); ok && e.says("file is too big") {
			return ErrTooLarge
		}
		return err
	}
	if info.Size > maxFetch {
		return ErrTooLarge
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.base+"/file/bot"+t.token+"/"+info.Path, nil)
	if err != nil {
		return errors.New("文件地址无效")
	}
	resp, err := outbound.Do(client, req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return &statusError{status: resp.StatusCode}
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, maxFetch+1))
	if err == nil && n > maxFetch {
		err = ErrTooLarge
	}
	return err
}

// keyboard 是消息下面的按钮，没有时去掉原有的。
func keyboard(rows [][]button) map[string]any {
	out := make([][]map[string]any, 0, len(rows))
	for _, row := range rows {
		line := make([]map[string]any, 0, len(row))
		for _, b := range row {
			item := map[string]any{"text": b.Text}
			switch {
			case b.WebApp:
				item["web_app"] = map[string]string{"url": b.URL}
			case b.URL != "":
				item["url"] = b.URL
			default:
				item["callback_data"] = b.Data
			}
			line = append(line, item)
		}
		out = append(out, line)
	}
	return map[string]any{"inline_keyboard": out}
}

// tapped 把插件的按钮交出去，再把结果告诉点的人。不占着收消息的循环。
func (t *telegram) tapped(ctx context.Context, h host, id string, from tgUser, chat tgChat, message, thread int64, data string) {
	ctx, cancel := context.WithTimeout(ctx, tapTimeout+5*time.Second)
	defer cancel()
	out := h.tap(ctx, place(chat, thread), strconv.FormatInt(message, 10), from.person(), strings.TrimPrefix(data, tapMark))
	var done bool
	// Telegram 最多显示 200 字。
	if err := t.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": id, "text": clip(out.Toast, 190), "show_alert": out.Alert && out.Toast != ""}, &done); err != nil {
		slog.Debug("没有回应 Telegram 的按钮", "error", err)
	}
}

// place 保留默认话题原来的群编号；其他话题按独立聊天室处理。
func place(chat tgChat, thread int64) string {
	id := strconv.FormatInt(chat.ID, 10)
	if thread > 1 {
		id += "/" + strconv.FormatInt(thread, 10)
	}
	return id
}

// tgMove 是群成员有变化。
type tgMove struct {
	Chat tgChat   `json:"chat"`
	From tgUser   `json:"from"`
	Old  tgMember `json:"old_chat_member"`
	New  tgMember `json:"new_chat_member"`
}

func (t *telegram) moved(ctx context.Context, h host, m *tgMove) {
	if m.Chat.Type != "group" && m.Chat.Type != "supergroup" {
		return
	}
	room, me := strconv.FormatInt(m.Chat.ID, 10), t.self()
	if m.Old.manages() != m.New.manages() {
		t.mu.Lock()
		delete(t.managers, room)
		t.mu.Unlock()
	}
	change := plugin.MemberChanged
	switch {
	case m.New.Status == "kicked":
		change = plugin.MemberBanned
	case m.Old.Status == "kicked" && m.New.Status == "left":
		change = plugin.MemberUnbanned
	case !m.Old.in() && m.New.in():
		change = plugin.MemberJoined
	case m.Old.in() && !m.New.in():
		change = plugin.MemberLeft
	case m.Old.manages() || m.New.manages():
		change = plugin.MemberChanged
	case m.New.Status == "restricted":
		change = plugin.MemberRestricted
	case m.Old.Status == "restricted" && m.New.Status == "member":
		change = plugin.MemberUnrestricted
	}
	p := plugin.MemberParams{RoomName: m.Chat.Title, Change: change, Person: m.New.User.person(), By: m.From.person()}
	p.Person.Manage, p.Person.Self, p.By.Self = m.New.manages(), m.New.User.ID == me, m.From.ID == me
	h.moved(ctx, room, p)
}

// announced 是群里“某人加入了群组”那条消息，名字里常常夹着广告。
func (t *telegram) announced(ctx context.Context, h host, m *tgMessage) {
	for _, u := range m.Joined {
		by := plugin.ChatPerson{}
		if m.From != nil {
			by = m.From.person()
		}
		h.moved(ctx, strconv.FormatInt(m.Chat.ID, 10), plugin.MemberParams{RoomName: m.Chat.Title, Change: plugin.MemberAnnounced, Person: u.person(), By: by, MessageID: strconv.FormatInt(m.ID, 10)})
	}
}

type tgMedia struct {
	tgFile
	Name     string  `json:"file_name"`
	Title    string  `json:"title"`
	MIME     string  `json:"mime_type"`
	Length   int     `json:"length"`
	Duration int     `json:"duration"`
	Thumb    *tgFile `json:"thumbnail"`
}

func (m tgMedia) attachment(kind string) plugin.Attachment {
	out := plugin.Attachment{Ref: m.ID, Kind: kind, Name: m.Name, MIME: m.MIME, Size: m.Size, Width: max(m.Width, m.Length), Height: max(m.Height, m.Length), Duration: m.Duration}
	if out.MIME == "" && m.Name != "" {
		out.MIME = telegramFileType(m.Name)
	}
	if out.Name == "" {
		out.Name = m.Title
	}
	if m.Thumb != nil {
		out.ThumbRef = m.Thumb.ID
	}
	return out
}

// attachments 说明消息带着什么，内容等插件要时再取。
func (m *tgMessage) attachments() (out []plugin.Attachment) {
	if n := len(m.Photo); n > 0 {
		best := m.Photo[n-1]
		out = append(out, plugin.Attachment{Ref: best.ID, Kind: plugin.AttachImage, MIME: "image/jpeg", Size: best.Size, Width: best.Width, Height: best.Height, ThumbRef: m.Photo[0].ID})
	}
	if s := m.Sticker; s != nil {
		v := plugin.Attachment{Ref: s.ID, Kind: plugin.AttachSticker, Name: s.Emoji, MIME: s.mime(), Size: s.Size, Width: s.Width, Height: s.Height}
		if s.Thumb != nil {
			v.ThumbRef = s.Thumb.ID
		}
		out = append(out, v)
	}
	for _, v := range []struct {
		kind  string
		media *tgMedia
	}{{plugin.AttachAnimation, m.Animation}, {plugin.AttachVideo, m.Video}, {plugin.AttachVideo, m.VideoNote}, {plugin.AttachVoice, m.Voice}, {plugin.AttachAudio, m.Audio}} {
		if v.media != nil {
			out = append(out, v.media.attachment(v.kind))
		}
	}
	if m.Document != nil && m.Animation == nil { // 动图会同时带着 document
		out = append(out, m.Document.attachment(plugin.AttachFile))
	}
	if c := m.Contact; c != nil {
		out = append(out, plugin.Attachment{Kind: plugin.AttachContact, Name: strings.TrimSpace(c.First + " " + c.Last + " " + c.Phone)})
	}
	if p := m.Poll; p != nil {
		words := append(make([]string, 0, 1+len(p.Options)), p.Question)
		for _, o := range p.Options {
			words = append(words, o.Text)
		}
		out = append(out, plugin.Attachment{Kind: plugin.AttachPoll, Name: strings.Join(words, "\n")})
	}
	if m.Story != nil {
		out = append(out, plugin.Attachment{Kind: plugin.AttachStory, Name: m.Story.Chat.Title})
	}
	return out
}

// mark 标出动态或暂时无法查看的内容；引用只带文字，不会重新下载原消息。
func mark(list []plugin.Attachment, all bool) string {
	var out strings.Builder
	for _, a := range list {
		var label string
		switch a.Kind {
		case plugin.AttachSticker:
			label = "贴纸"
		case plugin.AttachAnimation:
			label = "动图"
		case plugin.AttachVoice:
			label = "语音"
		case plugin.AttachVideo:
			label = "视频"
		case plugin.AttachAudio:
			label = "音频"
		case plugin.AttachContact:
			label = "联系人"
		case plugin.AttachPoll:
			label = "投票"
		case plugin.AttachStory:
			label = "动态"
		case plugin.AttachImage:
			if !all {
				continue
			}
			label = "图片"
		case plugin.AttachFile:
			if !all {
				continue
			}
			label = "文件"
		default:
			continue
		}
		out.WriteString("［" + label)
		if a.Name != "" {
			out.WriteString("：" + clip(strings.Join(strings.Fields(a.Name), " "), 200))
		}
		out.WriteString("］")
	}
	return out.String()
}

// full 是给插件看的完整内容，编号由 Service 补上平台。
func (t *telegram) full(m *tgMessage, person plugin.ChatPerson, edited bool) *plugin.ChatMessage {
	out := &plugin.ChatMessage{
		GroupID: place(m.Chat, 0), Room: plugin.RoomRef{RoomID: place(m.Chat, m.topicThread())},
		Sender: person, Text: m.Text + m.Caption, SentAt: m.Date, Edited: edited, Album: m.Album, Attachments: m.attachments(),
	}
	if m.hasReply() {
		out.ReplyTo = strconv.FormatInt(m.Reply.ID, 10)
	}
	if m.Via != nil {
		out.Via = m.Via.Username
	}
	if m.Quoted != nil && m.External != nil {
		out.Quote = m.Quoted.Text
	}
	if name, id, username := m.origin(); name != "" || id != "" {
		out.Forward = &plugin.ChatForward{ID: id, Name: name, Username: username}
	}
	add := func(link string) {
		if link != "" && !slices.Contains(out.Links, link) {
			out.Links = append(out.Links, link)
		}
	}
	for _, e := range m.Entities {
		switch e.Type {
		case "url":
			add(cut(out.Text, e))
		case "text_link":
			add(e.URL)
		}
	}
	if m.Markup != nil {
		for _, row := range m.Markup.Rows {
			for _, b := range row {
				add(b.URL)
			}
		}
	}
	return out
}

// origin 是转发的内容原来由谁说，不是转发的都为空。
func (m *tgMessage) origin() (name, id, username string) {
	f := m.Forward
	if f == nil {
		return "", "", ""
	}
	from := func(c *tgChat) (string, string, string) { return c.Title, strconv.FormatInt(c.ID, 10), c.Username }
	switch {
	case f.User != nil:
		return f.User.name(), strconv.FormatInt(f.User.ID, 10), f.User.Username
	case f.Sender != nil:
		return from(f.Sender)
	case f.Chat != nil:
		return from(f.Chat)
	}
	if f.Hidden == "" {
		return "某人", "", ""
	}
	return f.Hidden, "", ""
}
