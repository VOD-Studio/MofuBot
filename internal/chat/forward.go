package chat

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/VOD-Studio/mofubot/protocol"
)

const (
	maxForward      = 100
	maxForwardDepth = 3
	// forwardedMark 开头的消息是转发来的，给模型看时保留更多内容。
	forwardedMark = "［转发"
	lineLimit     = 600
	forwardLimit  = 3000
)

// withForward 把转发的内容接在消息自己的文字后面，附带其中的图片和文件。
func withForward(m protocol.ChatMessage) protocol.ChatMessage {
	if len(m.Forward) == 0 {
		return m
	}
	var b strings.Builder
	writeForward(&b, m.Forward, "", 1, &m.Images, &m.Files)
	text := clip(strings.TrimSuffix(b.String(), "\n"), max(0, maxText-utf8.RuneCountInString(m.Text)-2))
	if m.Text != "" {
		text += "\n" + m.Text
	}
	m.Text = text
	m.Images = m.Images[:min(len(m.Images), maxIncoming)]
	m.Files = m.Files[:min(len(m.Files), protocol.MaxChatFiles)]
	return m
}

func writeForward(b *strings.Builder, list []protocol.ForwardedMessage, indent string, depth int, images *[]string, files *[]protocol.ChatFile) {
	name := func(v protocol.ForwardedMessage) string {
		if n := strings.Join(strings.Fields(v.Name), " "); n != "" {
			return clip(n, 40)
		}
		return "某人"
	}
	if len(list) == 1 && len(list[0].Forward) == 0 {
		fmt.Fprintf(b, "%s%s自 %s］%s", indent, forwardedMark, name(list[0]), strings.ReplaceAll(list[0].Text, "\n", "\n"+indent))
		if n := len(list[0].Images); n > 0 {
			fmt.Fprintf(b, "［图片 %d 张］", n)
		}
		if n := len(list[0].Files); n > 0 {
			fmt.Fprintf(b, "［文件 %d 份］", n)
		}
		b.WriteByte('\n')
		*images = append(*images, list[0].Images...)
		*files = append(*files, list[0].Files...)
		return
	}
	fmt.Fprintf(b, "%s%s的聊天记录，共 %d 条］\n", indent, forwardedMark, len(list))
	for _, v := range list {
		fmt.Fprintf(b, "%s· %s：%s", indent, name(v), strings.ReplaceAll(v.Text, "\n", "\n"+indent+"  "))
		if n := len(v.Images); n > 0 {
			fmt.Fprintf(b, "［图片 %d 张］", n)
		}
		if n := len(v.Files); n > 0 {
			fmt.Fprintf(b, "［文件 %d 份］", n)
		}
		b.WriteByte('\n')
		*images = append(*images, v.Images...)
		*files = append(*files, v.Files...)
		if len(v.Forward) > 0 {
			if depth >= maxForwardDepth {
				fmt.Fprintf(b, "%s  %s的聊天记录，层数太多没有展开］\n", indent, forwardedMark)
				continue
			}
			writeForward(b, v.Forward, indent+"  ", depth+1, images, files)
		}
	}
}

func checkForward(list []protocol.ForwardedMessage) error {
	if len(list) > maxForward {
		return fmt.Errorf("%w: 转发的聊天记录最多 %d 条", ErrInvalid, maxForward)
	}
	for _, v := range list {
		for _, image := range v.Images {
			if !strings.HasPrefix(image, "data:image/") {
				return fmt.Errorf("%w: 图片必须是 data URL", ErrInvalid)
			}
		}
		if len(v.Files) > protocol.MaxChatFiles {
			return fmt.Errorf("%w: 文件最多 %d 个", ErrInvalid, protocol.MaxChatFiles)
		}
		for _, f := range v.Files {
			if _, _, _, err := f.Decode(); err != nil {
				return fmt.Errorf("%w: %s", ErrInvalid, err.Error())
			}
		}
		if err := checkForward(v.Forward); err != nil {
			return err
		}
	}
	return nil
}
