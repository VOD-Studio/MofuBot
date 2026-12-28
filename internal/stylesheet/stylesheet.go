// Package stylesheet 检查站长写的 CSS 能不能放到访客的页面上。
//
// 只看会不会带来网络请求和改动内部变量，不检查写得对不对：浏览器会跳过看不懂的部分。
package stylesheet

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// 能在参数里直接写地址的函数。image-set 和 image 里的字符串也是地址。
var fetches = map[string]bool{
	"url": true, "src": true, "image": true, "image-set": true, "-webkit-image-set": true,
}

// 参数里的内容要到浏览器里才知道，不能出现在地址里。
var opaque = map[string]bool{"var": true, "env": true, "attr": true, "if": true, "inherit": true}

var scheme = regexp.MustCompile(`^[a-z][a-z0-9+.-]*:`)

// Check 确认 css 不会让访客的浏览器去连别的网站，也不改以 reserved 里任何一项开头的变量。
//
// 地址只能是网站自己的相对地址或内嵌的 data: 图片：主题可以从别处导入，
// 外部地址会把访客的 IP 告诉别人，配合属性选择器还能猜出页面上的内容。
func Check(css string, reserved ...string) error {
	if !utf8.ValidString(css) || strings.ContainsRune(css, 0) {
		return fmt.Errorf("CSS 里有不能识别的字符")
	}
	s := scanner{text: css}
	// 正处在哪些函数的括号里
	var open []string
	inside := func() bool {
		for _, name := range open {
			if fetches[name] {
				return true
			}
		}
		return false
	}
	name := ""
	for s.next() {
		if name != "" && s.kind == colon {
			for _, prefix := range reserved {
				if strings.HasPrefix(name, prefix) {
					return fmt.Errorf("%s 是内部变量，不能在 CSS 里改", name)
				}
			}
		}
		if s.kind != space {
			name = ""
		}
		switch s.kind {
		case ident:
			if strings.HasPrefix(s.value, "--") {
				name = s.value
			}
		case at:
			if strings.EqualFold(s.value, "import") {
				return fmt.Errorf("不能用 @import 引用别处的样式，请把内容直接写进来")
			}
		case function:
			f := strings.ToLower(s.value)
			if opaque[f] && inside() {
				return fmt.Errorf("图片地址要直接写出来，不能用 %s()", f)
			}
			open = append(open, f)
		case paren:
			open = append(open, "")
		case closing:
			if len(open) > 0 {
				open = open[:len(open)-1]
			}
		case text:
			if inside() && !local(s.value) {
				return outside(s.value)
			}
		case address:
			if !local(s.value) {
				return outside(s.value)
			}
		}
	}
	return nil
}

func outside(address string) error {
	if r := []rune(address); len(r) > 60 {
		address = string(r[:60]) + "…"
	}
	return fmt.Errorf("CSS 里不能用别处的地址 %s，请用网站自己的相对地址，或 data: 图片", address)
}

// local 判断地址是否留在网站自己这里。和浏览器一样先去掉两端的空白与中间的换行，反斜杠当作斜杠。
func local(address string) bool {
	address = strings.TrimFunc(address, func(r rune) bool { return r <= ' ' })
	address = strings.NewReplacer("\t", "", "\n", "", "\r", "", `\`, "/").Replace(address)
	address = strings.ToLower(address)
	if strings.HasPrefix(address, "data:image/") {
		return true
	}
	return !strings.HasPrefix(address, "//") && !scheme.MatchString(address)
}

type kind int

const (
	other kind = iota
	space
	ident
	at
	function
	text
	address
	paren
	closing
	colon
)

// scanner 按 CSS Syntax Level 3 切分，只区分 Check 用得到的种类。转义写法会还原，
// 不能靠 \75rl( 之类的写法绕过。
type scanner struct {
	text  string
	pos   int
	kind  kind
	value string
}

func (s *scanner) peek() byte { return s.ahead(0) }

func (s *scanner) ahead(n int) byte {
	if s.pos+n < len(s.text) {
		return s.text[s.pos+n]
	}
	return 0
}

func blank(c byte) bool   { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }
func newline(c byte) bool { return c == '\n' || c == '\r' || c == '\f' }
func hex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
func named(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c >= 0x80
}

func (s *scanner) escaped() bool {
	return s.peek() == '\\' && s.pos+1 < len(s.text) && !newline(s.ahead(1))
}

func (s *scanner) next() bool {
	if s.pos >= len(s.text) {
		return false
	}
	s.kind, s.value = other, ""
	switch c := s.peek(); {
	case c == '/' && s.ahead(1) == '*':
		// 注释和空白一样，变量名与冒号之间可以有
		s.kind = space
		if end := strings.Index(s.text[s.pos+2:], "*/"); end >= 0 {
			s.pos += end + 4
		} else {
			s.pos = len(s.text)
		}
	case blank(c):
		s.kind = space
		s.pos++
	case c == '"' || c == '\'':
		s.pos++
		s.kind, s.value = text, s.quoted(c)
	case c == '(':
		s.kind = paren
		s.pos++
	case c == ')':
		s.kind = closing
		s.pos++
	case c == ':':
		s.kind = colon
		s.pos++
	case c == '@' && (named(s.ahead(1)) || s.ahead(1) == '\\'):
		s.pos++
		s.kind, s.value = at, s.name()
	case c >= '0' && c <= '9':
		// 数字连同单位一起跳过，单位不会是函数
		s.name()
	case named(c) || s.escaped():
		s.value = s.name()
		if s.peek() != '(' {
			s.kind = ident
			break
		}
		s.pos++
		s.kind = function
		if !strings.EqualFold(s.value, "url") {
			break
		}
		at := s.pos
		for blank(s.peek()) {
			at++
			s.pos++
		}
		if c := s.peek(); c != '"' && c != '\'' {
			s.pos = at
			s.kind, s.value = address, s.raw()
		}
	default:
		s.pos++
	}
	return true
}

func (s *scanner) name() string {
	var b strings.Builder
	for s.pos < len(s.text) {
		switch {
		case named(s.peek()):
			b.WriteByte(s.peek())
			s.pos++
		case s.escaped():
			s.pos++
			b.WriteRune(s.escape())
		default:
			return b.String()
		}
	}
	return b.String()
}

// escape 读取反斜杠之后的内容。
func (s *scanner) escape() rune {
	n := 0
	for n < 6 && hex(s.ahead(n)) {
		n++
	}
	if n == 0 {
		r, size := utf8.DecodeRuneInString(s.text[s.pos:])
		s.pos += size
		return r
	}
	v, _ := strconv.ParseUint(s.text[s.pos:s.pos+n], 16, 32)
	s.pos += n
	if s.peek() == '\r' && s.ahead(1) == '\n' {
		s.pos += 2
	} else if blank(s.peek()) {
		s.pos++
	}
	if v == 0 || v > utf8.MaxRune || v >= 0xd800 && v <= 0xdfff {
		return utf8.RuneError
	}
	return rune(v)
}

func (s *scanner) quoted(end byte) string {
	var b strings.Builder
	for s.pos < len(s.text) {
		switch c := s.peek(); {
		case c == end:
			s.pos++
			return b.String()
		case newline(c):
			// 没有写完的字符串到行尾为止
			return b.String()
		case c == '\\' && s.pos+1 < len(s.text) && newline(s.ahead(1)):
			s.pos += 2
			if s.text[s.pos-1] == '\r' && s.peek() == '\n' {
				s.pos++
			}
		case s.escaped():
			s.pos++
			b.WriteRune(s.escape())
		default:
			b.WriteByte(c)
			s.pos++
		}
	}
	return b.String()
}

// raw 读取 url( 之后没有引号的地址，连同右括号。
func (s *scanner) raw() string {
	var b strings.Builder
	for s.pos < len(s.text) {
		switch c := s.peek(); {
		case c == ')':
			s.pos++
			return b.String()
		case s.escaped():
			s.pos++
			b.WriteRune(s.escape())
		default:
			b.WriteByte(c)
			s.pos++
		}
	}
	return b.String()
}
