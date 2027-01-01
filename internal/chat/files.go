package chat

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/internal/settings"
	"github.com/VOD-Studio/mofubot/protocol"
)

const keepFiles = 6

// filed 是一条消息里附带的文件，缓存在内存中以便紧接着的几轮提问直接使用完整内容或原生 PDF。
type filed struct {
	id        string
	blocks    []string
	native    []llm.File
	summary   string
	described bool
	// attachments 是其中要读的文件，shown 表示已经在回答过程里写过在读它们。
	attachments []protocol.Attachment
	shown       bool
}

// ingestFiles 解析新消息附带的文件，把图片/语音分别送进既有链路，把文本与 PDF 缓存在房间状态里。
// 调用方持有 l.mu。返回可以直接落库的摘要。
func ingestFiles(l *live, m protocol.ChatMessage, blocked []string) string {
	if len(m.Files) == 0 || settings.Blocked(m.Text, blocked) {
		return ""
	}
	var imgURLs []string
	var entry filed
	entry.id = m.ID
	var summaries []string
	for _, f := range m.Files[:min(len(m.Files), protocol.MaxChatFiles)] {
		name, mime, data, err := f.Decode()
		if err != nil {
			continue
		}
		info := assistant.InspectFile(name, mime, data)
		read := protocol.Attachment{MessageID: m.ID, Name: clip(info.Name, 200)}
		switch info.Kind {
		case assistant.FileImage:
			if len(imgURLs) < maxImages {
				imgURLs = append(imgURLs, info.DataURL)
			}
			summaries = append(summaries, fmt.Sprintf("%s（%s）", info.Name, assistant.FormatSize(info.Size)))
		case assistant.FileAudio:
			l.voices = append(l.voices, voiced{m.ID, llm.Sound{MIME: info.MIME, Data: info.Raw}})
			l.voices = slices.Clone(l.voices[max(len(l.voices)-keepVoices, 0):])
			summaries = append(summaries, fmt.Sprintf("%s（%s）", info.Name, assistant.FormatSize(info.Size)))
		case assistant.FileNative:
			if info.MIME == "application/pdf" {
				read.Pages = assistant.PDFPages(data)
			}
			entry.native, entry.attachments = append(entry.native, llm.File{Name: info.Name, Data: info.DataURL}), append(entry.attachments, read)
			entry.blocks = append(entry.blocks, assistant.FormatFileBlock(info))
			summaries = append(summaries, fmt.Sprintf("%s（%s）", info.Name, assistant.FormatSize(info.Size)))
		case assistant.FileText:
			if !settings.Blocked(info.Text, blocked) {
				entry.attachments = append(entry.attachments, read)
				entry.blocks = append(entry.blocks, assistant.FormatFileBlock(info))
				summaries = append(summaries, fmt.Sprintf("%s（%s）：%s", info.Name, assistant.FormatSize(info.Size), clip(info.Text, 600)))
			} else {
				summaries = append(summaries, fmt.Sprintf("%s（%s）", info.Name, assistant.FormatSize(info.Size)))
			}
		default:
			entry.blocks = append(entry.blocks, assistant.FormatFileBlock(info))
			summaries = append(summaries, fmt.Sprintf("%s（%s，%s）", info.Name, info.MIME, assistant.FormatSize(info.Size)))
		}
	}
	if len(imgURLs) > 0 {
		l.pictures = append(l.pictures, pictured{id: m.ID, images: imgURLs})
		l.pictures = slices.Clone(l.pictures[max(len(l.pictures)-keepPictured, 0):])
	}
	summary := clip(strings.Join(summaries, "\n"), 3000)
	if len(entry.blocks) > 0 || len(entry.native) > 0 {
		entry.summary = summary
		// 仅含原生文档（如 PDF）时需要在回复前补写一份摘要供后续检索。
		entry.described = len(entry.native) == 0
		l.files = append(l.files, entry)
		l.files = slices.Clone(l.files[max(len(l.files)-keepFiles, 0):])
	}
	return summary
}

// filesFor 找出这次要回应的消息在说哪些文件，返回原生文件块、已提取的完整文本块和所在消息序号。
func filesFor(l *live, messages []Message, target int) ([]llm.File, []string, int) {
	order := []int{target - 1}
	if reply := messages[target-1].ReplyTo; reply != "" {
		if i := slices.IndexFunc(messages, func(m Message) bool { return m.ID == reply }); i >= 0 {
			order = append(order, i)
		}
	}
	for i := target - 2; i >= max(target-6, 0); i-- {
		order = append(order, i)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, i := range order {
		for _, f := range l.files {
			if f.id == messages[i].ID {
				return slices.Clone(f.native), slices.Clone(f.blocks), i + 1
			}
		}
	}
	return nil, nil, 0
}

// readIncomingFiles 为新收到的原生文件（如 PDF）生成文字摘要并保存，之后不用重复识别。
func (s *Service) readIncomingFiles(ctx context.Context, siteID, roomID string, l *live, d *draft) {
	l.mu.Lock()
	var fresh []filed
	var reading []protocol.Attachment
	for i, f := range l.files {
		if !f.shown {
			reading = append(reading, f.attachments...)
			l.files[i].shown = true
		}
		if !f.described && len(f.native) > 0 {
			fresh = append(fresh, f)
			l.files[i].described = true
		}
	}
	l.mu.Unlock()
	if len(fresh) == 0 && len(reading) == 0 {
		return
	}
	done := d.doing("读文件", protocol.IconFile, reading...)
	var failed atomic.Bool
	defer func() {
		if failed.Load() {
			done("error")
		} else {
			done("ok")
		}
	}()
	var wg sync.WaitGroup
	defer wg.Wait()
	for _, item := range fresh {
		wg.Go(func() {
			var notes []string
			for _, nf := range item.native {
				if desc := s.Assistant.DescribeFile(ctx, siteID, nf); desc != "" {
					notes = append(notes, nf.Name+"："+desc)
				}
			}
			if ctx.Err() != nil {
				l.mu.Lock()
				for i := range l.files {
					if l.files[i].id == item.id {
						l.files[i].described, l.files[i].shown = false, false
					}
				}
				l.mu.Unlock()
				failed.Store(true)
				return
			}
			if len(notes) > 0 {
				combined := strings.Join(notes, "\n")
				if item.summary != "" {
					combined = item.summary + "\n" + combined
				}
				if err := s.saveFilesNote(ctx, siteID, roomID, item.id, clip(combined, 3000)); err != nil {
					slog.Warn("保存聊天文件摘要失败", "error", err)
					failed.Store(true)
				}
			}
		})
	}
}
