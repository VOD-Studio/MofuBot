package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/thesyncim/gopus/container/ogg"

	"github.com/VOD-Studio/mofubot/internal/llm"
	"github.com/VOD-Studio/mofubot/protocol"
)

type tgSticker struct {
	tgFile
	Emoji    string  `json:"emoji"`
	Animated bool    `json:"is_animated"`
	Video    bool    `json:"is_video"`
	Thumb    *tgFile `json:"thumbnail"`
}

func (s tgSticker) mime() string {
	switch {
	case s.Video:
		return "video/webm"
	case s.Animated:
		return "application/x-tgsticker"
	default:
		return "image/webp"
	}
}

func telegramFileType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".ogg":
		return "audio/ogg"
	case ".m4a":
		return "audio/mp4"
	case ".weba":
		return "audio/webm"
	case ".tgs":
		return "application/x-tgsticker"
	}
	kind, _, _ := strings.Cut(mime.TypeByExtension(path.Ext(name)), ";")
	return kind
}

func telegramPartType(name string, data []byte) string {
	if kind := telegramFileType(name); kind != "" {
		return kind
	}
	kind, _, _ := strings.Cut(http.DetectContentType(data), ";")
	return kind
}

// attach 取回能看的图片、动图或缩略图、能听的语音及普通文件。插件可另外获取原附件。
func (t *telegram) attach(ctx context.Context, m *tgMessage, out *protocol.ChatMessage) {
	get := func(f tgFile) []byte {
		data, err := t.file(ctx, f)
		if err != nil {
			slog.Warn("取回 Telegram 附件失败", "error", err)
			return nil
		}
		return data
	}
	addPicture := func(f tgFile) bool {
		if image := picture(get(f)); image != "" {
			out.Images = append(out.Images, image)
			return true
		}
		return false
	}
	if n := len(m.Photo); n > 0 && !addPicture(m.Photo[min(n-1, 2)]) {
		out.Text += "［图片］"
	}
	if s := m.Sticker; s != nil {
		if (s.Animated || s.Video || !addPicture(s.tgFile)) && s.Thumb != nil {
			addPicture(*s.Thumb)
		}
	}
	if a := m.Animation; a != nil {
		// Telegram 可能把 GIF 转为无声 MP4；这时只看缩略图，不下载用不上的视频。
		kind := a.MIME
		if kind == "" || kind == "application/octet-stream" {
			kind = telegramFileType(a.Name)
		}
		if (strings.HasPrefix(kind, "video/") || !addPicture(a.tgFile)) && a.Thumb != nil {
			addPicture(*a.Thumb)
		}
	}
	if v := m.Voice; v != nil {
		data := get(v.tgFile)
		if kind := llm.SoundMIME(data); kind != "" {
			out.Voice = dataURL(kind, data)
		}
	}
	if d := m.Document; d != nil && m.Animation == nil {
		if data := get(d.tgFile); len(data) != 0 {
			kind := d.MIME
			if kind == "" {
				kind = telegramPartType(d.Name, data)
			}
			out.Files = append(out.Files, protocol.NewChatFile(d.Name, kind, data))
		} else if strings.TrimSpace(d.Name) == "" {
			out.Text += "［文件］"
		} else {
			out.Text += "［文件：" + protocol.CleanFileName(d.Name) + "］"
		}
	}
}

const tgMediaRefused = "unsupported attachment format"

type tgUpload struct {
	method, field, name string
}

func tgDocument(name string) tgUpload { return tgUpload{"sendDocument", "document", name} }

func telegramImage(data []byte, mime string, sticker bool) tgUpload {
	switch http.DetectContentType(data) {
	case "image/gif":
		return tgUpload{"sendAnimation", "animation", "animation.gif"}
	case "image/webp":
		if sticker {
			return tgUpload{"sendSticker", "sticker", "sticker.webp"}
		}
		return tgUpload{"sendPhoto", "photo", "picture.webp"}
	case "image/jpeg":
		return tgUpload{"sendPhoto", "photo", "picture.jpg"}
	case "image/png":
		return tgUpload{"sendPhoto", "photo", "picture.png"}
	}
	if sticker && mime == "application/x-tgsticker" && bytes.HasPrefix(data, []byte{0x1f, 0x8b}) {
		return tgUpload{"sendSticker", "sticker", "sticker.tgs"}
	}
	if bytes.HasPrefix(data, []byte("\x1a\x45\xdf\xa3")) {
		if sticker && mime == "video/webm" {
			return tgUpload{"sendSticker", "sticker", "sticker.webm"}
		}
		return tgDocument("animation.webm")
	}
	if mime == "video/mp4" && len(data) >= 12 && string(data[4:8]) == "ftyp" {
		return tgUpload{"sendAnimation", "animation", "animation.mp4"}
	}
	if sticker {
		return tgDocument("sticker")
	}
	return tgDocument("picture")
}

func (t *telegram) sendMedia(ctx context.Context, out outgoing, text string, entities []tgEntity, values map[string]string) (string, error) {
	var media tgUpload
	var data []byte
	var err error
	switch {
	case out.File != nil:
		var name string
		name, _, data, err = out.File.Decode()
		media = tgDocument(name)
	case out.Voice != "":
		media, data, err = telegramVoiceUpload(ctx, out.Voice, values)
	default:
		var kind string
		source := out.Image
		if out.Sticker != "" {
			source = out.Sticker
		}
		kind, data, err = decode(source)
		media = telegramImage(data, kind, out.Sticker != "")
	}
	if err != nil {
		return "", err
	}
	if len(out.buttons) > 0 {
		raw, _ := json.Marshal(keyboard(out.buttons))
		values["reply_markup"] = string(raw)
	}
	if reply := telegramReply(out.ReplyTo); reply != nil {
		raw, _ := json.Marshal(reply)
		values["reply_parameters"] = string(raw)
	}
	shortCaption := text != "" && units(text) <= 1024
	id, err := t.uploadMedia(ctx, media, data, values, text, entities, shortCaption)
	if refusal, ok := errors.AsType[tgRefusal](err); ok && media.field != "document" && refusal.reason == tgMediaRefused {
		// 只有 Telegram 明确拒绝了该媒体格式时才能改发原文件。网络错误不能重发，可能已经送到了。
		media = tgDocument(media.name)
		delete(values, "duration")
		id, err = t.uploadMedia(ctx, media, data, values, text, entities, shortCaption)
	}
	if err != nil || text == "" || (media.field != "sticker" && shortCaption) {
		return id, err
	}
	// 贴纸没有说明字段。超过 Telegram 附件说明上限的文字也得另发，不能截断。
	delete(values, "reply_markup")
	delete(values, "reply_parameters")
	delete(values, "duration")
	_, err = t.sendText(ctx, text, entities, values, id, nil, out.noPreview)
	return id, err
}

func (t *telegram) uploadMedia(ctx context.Context, media tgUpload, data []byte, values map[string]string, text string, entities []tgEntity, shortCaption bool) (string, error) {
	if shortCaption && media.field != "sticker" {
		values["caption"] = text
		if len(entities) > 0 {
			raw, _ := json.Marshal(entities)
			values["caption_entities"] = string(raw)
		}
	}
	return t.upload(ctx, media.method, media.field, media.name, data, values)
}

func telegramVoiceUpload(ctx context.Context, source string, values map[string]string) (tgUpload, []byte, error) {
	kind, data, err := decode(source)
	if err != nil {
		return tgUpload{}, nil, err
	}
	if sniffed := llm.SoundMIME(data); sniffed != "" {
		kind = sniffed
	}
	switch kind {
	case "audio/mpeg", "audio/mp3", "audio/wav", "audio/wave", "audio/x-wav":
		var seconds int
		data, seconds, err = telegramVoice(ctx, kind, data)
		if err != nil {
			return tgUpload{}, nil, err
		}
		values["duration"] = strconv.Itoa(seconds)
	case "audio/ogg":
		if _, err := ogg.NewReader(bytes.NewReader(data)); err != nil {
			return tgDocument("voice.ogg"), data, nil // 例如 Ogg/Vorbis，不是 Telegram 的 Ogg/Opus 语音。
		}
	case "audio/mp4", "audio/x-m4a":
		return tgUpload{"sendVoice", "voice", "voice.m4a"}, data, nil
	case "audio/webm":
		return tgDocument("voice.weba"), data, nil
	default:
		return tgDocument("voice"), data, nil
	}
	return tgUpload{"sendVoice", "voice", "voice.ogg"}, data, nil
}

func telegramBadMedia(detail string) bool {
	for _, code := range []string{"sticker_invalid", "sticker_file_invalid", "sticker_png_dimensions", "image_process_failed", "photo_invalid_dimensions", "video_file_invalid", "animation_invalid", "voice_invalid", "wrong file type"} {
		if strings.Contains(detail, code) {
			return true
		}
	}
	return false
}

func telegramReply(id string) map[string]any {
	if id, err := strconv.ParseInt(id, 10, 64); err == nil && id > 0 {
		return map[string]any{"message_id": id, "allow_sending_without_reply": true}
	}
	return nil
}

func (t *telegram) sendText(ctx context.Context, text string, entities []tgEntity, values map[string]string, replyTo string, buttons [][]button, noPreview bool) (string, error) {
	message := map[string]any{"text": text, "entities": entities}
	for k, v := range values {
		message[k] = v
	}
	if reply := telegramReply(replyTo); reply != nil {
		message["reply_parameters"] = reply
	}
	if noPreview {
		message["link_preview_options"] = map[string]bool{"is_disabled": true}
	}
	if len(buttons) > 0 {
		message["reply_markup"] = keyboard(buttons)
	}
	var sent tgMessage
	err := t.call(ctx, "sendMessage", message, &sent)
	return strconv.FormatInt(sent.ID, 10), err
}
