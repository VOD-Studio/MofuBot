package platform

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/protocol"
	"github.com/VOD-Studio/mofubot/sdk/plugin"

	"github.com/VOD-Studio/mofubot/internal/outbound"
)

// adapter 是一个平台账号的收发实现。新增平台时实现它，并登记到 kinds。
//
// 编号都用平台自己的写法，前缀由 Service 处理。send 与 reachable 会与 run 同时调用。
type adapter interface {
	// run 连接平台并转交消息，直到 ctx 取消或连接中断。中断后 Service 会再次调用。
	run(ctx context.Context, h host) error
	// send 发出一条消息，返回平台给它的编号。平台不支持的内容改用文字，正在输入等可以忽略。
	send(ctx context.Context, out outgoing) (string, error)
	// reachable 表示现在能不能向聊天室发言。
	reachable(room string) bool
	abilities() abilities
}

// abilities 是平台支持的内容。
type abilities struct {
	Pictures bool `json:"pictures"`
	Voice    bool `json:"voice"`
	Files    bool `json:"files"`
	// Groups 表示可以在群里使用。
	Groups bool `json:"groups"`
	// Buttons 表示消息下面可以带按钮。
	Buttons bool `json:"buttons"`
}

// host 是 run 能使用的外部能力。
type host struct {
	// ready 在连上之后调用。name 是平台上的账号，hint 提醒管理员还需要处理的事。
	ready func(name, hint string)
	// receive 转交一条消息。返回错误时消息没有保存，应稍后重新领取。full 是给插件看的完整内容，平台不提供时为空，编号都用平台自己的写法。
	receive func(ctx context.Context, in protocol.ChatIncoming, full *plugin.ChatMessage) error
	// press 在有人点了 button.Data 不为空的按钮后调用。handle 是他在平台上的用户名。
	press func(ctx context.Context, room, person, handle, data string) error
	// tap 在有人点了插件发出的按钮后调用，返回要告诉他的话。
	tap func(ctx context.Context, room, message string, person plugin.ChatPerson, data string) plugin.PressResult
	// moved 在群成员有变化时调用，change 里的编号用平台自己的写法。
	moved func(ctx context.Context, room string, change plugin.MemberParams)
	// state 是上次用 save 保存的内容，第一次为空。
	state json.RawMessage
	save  func(state any)
	// commands 区分私聊、群成员和群管理员。群管理员并不是网站管理员。
	commands func(ctx context.Context, direct, managers bool) ([]protocol.ChatCommand, error)
	// renameRoom 只更名，不以改名通知新建聊天室或刷新活跃时间。
	renameRoom func(ctx context.Context, room, name string) error
	// look 是机器人现在的样子，decide 保存新账号的资料要不要跟着它。
	look   func(ctx context.Context) (look, error)
	decide func(ctx context.Context, profile string) error
	// bot 更新后台看到的平台资料。
	bot func(Bot)
	// managed 在它代建的机器人建好或换了令牌后调用。
	managed func(id int64, username string)
}

// look 是平台上应该有的样子。
type look struct {
	// Profile 见 Account。
	Profile             string
	Name, About, Avatar string
	Hidden              []string
}

// outgoing 是要发出的消息。
type outgoing struct {
	protocol.ChatOutgoing
	// names 是文字里被 @ 的人的名字。
	names map[string]string
	// buttons 是文字下面的几行按钮，平台不支持时由 say 写成文字。
	buttons [][]button
	// rich 表示文字里有 plugin.ChatStyle.Markdown 的写法，noPreview 不显示网址的预览。
	rich, noPreview bool
}

// piece 是文字里要特别显示的一段，kind 为空时就是普通文字。
type piece struct{ kind, text, value string }

// richText 依次匹配转义、@、链接、加粗和代码。
var richText = regexp.MustCompile("\\\\([\\\\`*\\[\\]<])|<@([^<>\\s]+)>|\\[((?:\\\\.|[^\\]\\\\\n])+)\\]\\((https://[^\\s()]+)\\)|\\*\\*((?:\\\\.|[^*\\\\\n])+)\\*\\*|`((?:\\\\.|[^`\\\\\n])+)`")

var unescape = regexp.MustCompile("\\\\([\\\\`*\\[\\]<])")

// richLine 是按行拆开后的文字。quote 仅在 rich 为真时出现，对应 Telegram 的引用块或折叠引用块。
type richLine struct {
	quote string
	text  string
}

// lines 按行拆分消息。rich 为真时识别 "> "（引用块）和 ">> "（折叠引用块）。
func (o outgoing) lines() []richLine {
	if !o.rich {
		return []richLine{{text: o.Text}}
	}
	raw := strings.Split(o.Text, "\n")
	out := make([]richLine, 0, len(raw))
	for _, line := range raw {
		switch {
		case line == ">>":
			out = append(out, richLine{quote: "expandable_blockquote"})
		case strings.HasPrefix(line, ">> "):
			out = append(out, richLine{quote: "expandable_blockquote", text: strings.TrimPrefix(line, ">> ")})
		case line == ">":
			out = append(out, richLine{quote: "blockquote"})
		case strings.HasPrefix(line, "> "):
			out = append(out, richLine{quote: "blockquote", text: strings.TrimPrefix(line, "> ")})
		default:
			out = append(out, richLine{text: line})
		}
	}
	return out
}

// pieces 把一段文字拆成几段。没有名字的 @ 去掉。
func (o outgoing) pieces(src string) (out []piece) {
	pattern := mentioned
	if o.rich {
		pattern = richText
	}
	at := 0
	for _, m := range pattern.FindAllStringSubmatchIndex(src, -1) {
		group := func(i int) string {
			if 2*i+1 >= len(m) || m[2*i] < 0 {
				return ""
			}
			return src[m[2*i]:m[2*i+1]]
		}
		clean := func(i int) string { return unescape.ReplaceAllString(group(i), "$1") }
		out = append(out, piece{text: src[at:m[0]]})
		at = m[1]
		person := group(1)
		if o.rich {
			person = group(2)
		}
		switch {
		case person != "":
			if name := o.names[person]; name != "" {
				out = append(out, piece{kind: "text_mention", text: "@" + name, value: person})
			}
		case group(1) != "":
			out = append(out, piece{text: group(1)})
		case group(4) != "":
			out = append(out, piece{kind: "text_link", text: clean(3), value: group(4)})
		case group(5) != "":
			out = append(out, piece{kind: "bold", text: clean(5)})
		case group(6) != "":
			out = append(out, piece{kind: "code", text: clean(6)})
		}
	}
	return append(out, piece{text: src[at:]})
}

// button 点了以后打开 URL，或把 Data 交回来，只填其中一项。
type button struct {
	Text, URL, Data string
	// WebApp 仅供宿主在私聊里打开自己的 HTTPS 应用，普通插件链接不使用。
	WebApp bool
}

// opener 是能用网址打开和机器人私聊的平台，payload 会作为 /start 的参数带来。还没有连上时返回空。
type opener interface{ open(payload string) string }

var mentioned = regexp.MustCompile(`<@([^<>\s]+)>`)

// plain 把 @ 写成名字，用于不能真正 @ 人的平台。
func (o outgoing) plain() string {
	var b strings.Builder
	for i, line := range o.lines() {
		if i > 0 {
			b.WriteByte('\n')
		}
		for _, p := range o.pieces(line.text) {
			b.WriteString(p.text)
			if p.kind == "text_link" {
				b.WriteString("（" + p.value + "）")
			}
		}
	}
	return b.String()
}

// permanentError 表示需要管理员处理的问题，不必频繁重试。
type permanentError struct{ message string }

func (e permanentError) Error() string { return e.message }

func permanent(format string, args ...any) error { return permanentError{fmt.Sprintf(format, args...)} }

const maxMedia = 10 << 20

var client = &http.Client{Timeout: 100 * time.Second, Transport: outbound.Transport(nil)}

// statusError 是平台返回的非 2xx 响应。
type statusError struct {
	status int
	body   []byte
}

func (e *statusError) Error() string {
	return fmt.Sprintf("平台返回 %d：%s", e.status, clip(string(e.body), 200))
}

// request 发出 JSON 请求并解析结果，in 与 out 可以为 nil。
func request(ctx context.Context, method, address string, header http.Header, in, out any) (http.Header, error) {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		body = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return do(req, out)
}

func do(req *http.Request, out any) (http.Header, error) {
	resp, err := outbound.Do(client, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, &statusError{resp.StatusCode, raw}
	}
	if out == nil {
		return resp.Header, nil
	}
	return resp.Header, json.Unmarshal(raw, out)
}

// download 取回平台上的文件。
func download(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("文件地址无效")
	}
	resp, err := outbound.Do(client, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, &statusError{status: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMedia+1))
	if err == nil && len(data) > maxMedia {
		err = errors.New("文件太大")
	}
	return data, err
}

// picture 把图片写成 data URL，内容不是图片时返回空。
func picture(data []byte) string {
	if mime := http.DetectContentType(data); strings.HasPrefix(mime, "image/") {
		return dataURL(mime, data)
	}
	return ""
}

// detectMIME 按扩展名和内容推断文件的 MIME 类型，去掉字符集参数。
func detectMIME(name string, data []byte) string {
	if ext := path.Ext(name); ext != "" {
		if kind := mime.TypeByExtension(ext); kind != "" {
			kind, _, _ = strings.Cut(kind, ";")
			return strings.TrimSpace(kind)
		}
	}
	kind, _, _ := strings.Cut(http.DetectContentType(data), ";")
	return strings.TrimSpace(kind)
}

func dataURL(mime string, data []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func decode(address string) (mime string, data []byte, err error) {
	head, encoded, ok := strings.Cut(address, ";base64,")
	if !ok {
		return "", nil, errors.New("附件格式不正确")
	}
	data, err = base64.StdEncoding.DecodeString(encoded)
	mime, _, _ = strings.Cut(strings.TrimPrefix(head, "data:"), ";")
	return mime, data, err
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// wait 等待一段时间，ctx 取消时立即返回 false。
func wait(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// tail 取编号的末尾几位，用来区分没有名字的人。
func tail(id string) string { return id[max(len(id)-4, 0):] }
