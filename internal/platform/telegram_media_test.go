package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/protocol"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func telegramTestImages(t *testing.T) (gif, webp []byte) {
	t.Helper()
	gif, err := base64.StdEncoding.DecodeString(pixel)
	if err != nil {
		t.Fatal(err)
	}
	webp, err = os.ReadFile("../sticker/mofu/hi.webp")
	if err != nil {
		t.Fatal(err)
	}
	return gif, webp
}

func TestTelegramIncomingMedia(t *testing.T) {
	gif, webp := telegramTestImages(t)
	m4a := []byte("\x00\x00\x00\x18ftypM4A \x00\x00\x00\x00M4A isom")
	files := map[string][]byte{"gif": gif, "static": webp, "thumb": webp, "voice": m4a, "broken": []byte("not audio")}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /botTOK/getFile", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		id := in["file_id"]
		if id == "oversize" {
			_, _ = io.WriteString(w, `{"ok":true,"result":{"file_path":"unread","file_size":10485761}}`)
			return
		}
		if _, ok := files[id]; !ok {
			t.Errorf("不应下载原始 MP4、动态贴纸或重复附件：%s", id)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]string{"file_path": id}})
	})
	mux.HandleFunc("GET /file/botTOK/{ref}", func(w http.ResponseWriter, r *http.Request) {
		data, ok := files[r.PathValue("ref")]
		if !ok {
			t.Errorf("不应尝试下载超限的文件：%s", r.PathValue("ref"))
		}
		_, _ = w.Write(data)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	tg := newTelegram(map[string]string{"token": "TOK", "base_url": server.URL})
	tg.me = tgUser{ID: 99, Username: "mofubot"}
	for _, tc := range []struct {
		name, fields, text, image, voice string
		kind, mime, ref, thumb           string
	}{
		{"静态贴纸", `"sticker":{"file_id":"static","width":512,"height":512,"emoji":"🐱"}`, "［贴纸：🐱］", "static", "", plugin.AttachSticker, "image/webp", "static", ""},
		{"动态贴纸", `"sticker":{"file_id":"lottie","width":512,"height":512,"emoji":"⭐","is_animated":true,"thumbnail":{"file_id":"thumb"}}`, "［贴纸：⭐］", "thumb", "", plugin.AttachSticker, "application/x-tgsticker", "lottie", "thumb"},
		{"视频贴纸无缩略图", `"sticker":{"file_id":"sticker-video","emoji":"🐟","is_video":true}`, "［贴纸：🐟］", "", "", plugin.AttachSticker, "video/webm", "sticker-video", ""},
		{"GIF 保留字节且不重复读文件", `"caption":"看看", "animation":{"file_id":"gif","file_name":"party.gif","mime_type":"image/gif"}, "document":{"file_id":"duplicate"}`, "看看［动图：party.gif］", "gif", "", plugin.AttachAnimation, "image/gif", "gif", ""},
		{"Telegram 转成 MP4 的 GIF", `"animation":{"file_id":"video","file_name":"party.mp4","mime_type":"video/mp4","thumbnail":{"file_id":"thumb"}}`, "［动图：party.mp4］", "thumb", "", plugin.AttachAnimation, "video/mp4", "video", "thumb"},
		{"MP4 动图无缩略图", `"animation":{"file_id":"video","file_name":"party.mp4"}`, "［动图：party.mp4］", "", "", plugin.AttachAnimation, "video/mp4", "video", ""},
		{"实际是 M4A 的语音", `"caption":"给你听", "voice":{"file_id":"voice","mime_type":"audio/mp4","duration":5}`, "给你听［语音］", "", "voice", plugin.AttachVoice, "audio/mp4", "voice", ""},
		{"不识别的语音保留消息", `"caption":"请听", "voice":{"file_id":"broken","mime_type":"audio/ogg"}`, "请听［语音］", "", "", plugin.AttachVoice, "audio/ogg", "broken", ""},
		{"语音实际超限仍保留说明", `"caption":"原说明", "voice":{"file_id":"oversize","mime_type":"audio/ogg"}`, "原说明［语音］", "", "", plugin.AttachVoice, "audio/ogg", "oversize", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var u tgUpdate
			if err := json.Unmarshal([]byte(`{"message":{"message_id":12,"date":1767225600,"from":{"id":1,"first_name":"Alice"},"chat":{"id":-100,"type":"supergroup","title":"群","is_forum":true},"message_thread_id":9,"is_topic_message":true,`+tc.fields+`}}`), &u); err != nil {
				t.Fatal(err)
			}
			delivered := false
			h := host{receive: func(_ context.Context, in protocol.ChatIncoming, full *plugin.ChatMessage) error {
				delivered = true
				if in.Room.ID != "-100/9" || full.GroupID != "-100" || full.Room.RoomID != "-100/9" || in.Message.Text != tc.text || len(in.Message.Files) != 0 {
					t.Fatalf("媒体归属或说明丢失：room=%+v group=%q text=%q files=%d", in.Room, full.GroupID, in.Message.Text, len(in.Message.Files))
				}
				if tc.image == "" && len(in.Message.Images) != 0 || tc.image != "" && (len(in.Message.Images) != 1 || in.Message.Images[0] != picture(files[tc.image])) {
					t.Error("图片或缩略图内容不符")
				}
				if tc.voice == "" && in.Message.Voice != "" || tc.voice != "" && in.Message.Voice != dataURL("audio/mp4", m4a) {
					t.Error("语音格式或字节不符")
				}
				if a := full.Attachments; len(a) != 1 || a[0].Kind != tc.kind || a[0].MIME != tc.mime || a[0].Ref != tc.ref || a[0].ThumbRef != tc.thumb {
					t.Errorf("原始附件或缩略图没有留给插件：%+v", a)
				}
				return nil
			}}
			if err := tg.take(t.Context(), h, u); err != nil || !delivered {
				t.Fatalf("附件消息没有进入对话：%v", err)
			}
		})
	}
}

func TestTelegramOutgoingMedia(t *testing.T) {
	gif, webp := telegramTestImages(t)
	m4a := []byte("\x00\x00\x00\x18ftypM4A \x00\x00\x00\x00M4A isom")
	webm := []byte("\x1a\x45\xdf\xa3\x00\x00webm")
	type sent struct {
		method, name, mime, thread, caption, reply, markup, entities string
		text                                                         string
		data                                                         []byte
	}
	requests := make(chan sent, 12)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := sent{method: strings.TrimPrefix(r.URL.Path, "/botTOK/")}
		if v.method == "sendMessage" {
			var in map[string]json.RawMessage
			_ = json.NewDecoder(r.Body).Decode(&in)
			_ = json.Unmarshal(in["text"], &v.text)
			_ = json.Unmarshal(in["message_thread_id"], &v.thread)
			v.reply = string(in["reply_parameters"])
		} else {
			if err := r.ParseMultipartForm(4 << 20); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			v.thread, v.caption = r.FormValue("message_thread_id"), r.FormValue("caption")
			v.reply, v.markup, v.entities = r.FormValue("reply_parameters"), r.FormValue("reply_markup"), r.FormValue("caption_entities")
			field := map[string]string{"sendSticker": "sticker", "sendAnimation": "animation", "sendVoice": "voice", "sendDocument": "document"}[v.method]
			f, header, err := r.FormFile(field)
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			v.name, v.mime = header.Filename, header.Header.Get("Content-Type")
			v.data, _ = io.ReadAll(f)
			_ = f.Close()
		}
		requests <- v
		if v.method == "sendSticker" && v.thread == "8" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"ok":false,"error_code":400,"description":"Bad Request: STICKER_INVALID"}`)
			return
		}
		if v.method == "sendSticker" && v.thread == "6" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"ok":false,"error_code":400,"description":"Bad Request: CHAT_SEND_STICKERS_FORBIDDEN"}`)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":77}}`)
	}))
	defer server.Close()
	tg := newTelegram(map[string]string{"token": "TOK", "base_url": server.URL})
	for _, tc := range []struct {
		name, room, kind, method, file, mime string
		data                                 []byte
		companion, refused, fallback         bool
	}{
		{"动图", "-100/9", "image", "sendAnimation", "animation.gif", "image/gif", gif, false, false, false},
		{"贴纸和说明", "-100/9", "sticker", "sendSticker", "sticker.webp", "image/webp", webp, true, false, false},
		{"不合贴纸规格保留原文件和说明", "-100/8", "sticker", "sendDocument", "sticker.webp", "image/webp", webp, false, false, true},
		{"拒绝权限不换接口再发", "-100/6", "sticker", "sendSticker", "sticker.webp", "image/webp", webp, false, true, false},
		{"M4A 原生语音", "-100/9", "voice", "sendVoice", "voice.m4a", "audio/mp4", m4a, false, false, false},
		{"WebM 音频可下载", "-100", "voice", "sendDocument", "voice.weba", "audio/webm", webm, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				for len(requests) != 0 {
					<-requests
				}
			}()
			out := outgoing{ChatOutgoing: protocol.ChatOutgoing{RoomID: tc.room, ReplyTo: "24", Text: "一只猫 **来了**"}, rich: true, buttons: [][]button{{{Text: "详情", Data: "look"}}}}
			switch tc.kind {
			case "image":
				out.Image = dataURL("image/gif", tc.data)
			case "sticker":
				out.Sticker = dataURL("image/webp", tc.data)
			case "voice":
				out.Voice = dataURL(tc.mime, tc.data)
			}
			id, err := tg.send(t.Context(), out)
			if tc.refused && !errors.Is(err, ErrRefused) || !tc.refused && (err != nil || id != "77") {
				t.Fatalf("发送不符：id=%q err=%v", id, err)
			}
			take := func() sent {
				t.Helper()
				select {
				case v := <-requests:
					return v
				default:
					t.Fatal("Bot API 没有收到请求")
					return sent{}
				}
			}
			if tc.fallback {
				if native := take(); native.method != "sendSticker" || native.caption != "" {
					t.Errorf("未先尝试原生贴纸：%+v", native)
				}
			}
			v := take()
			_, thread, _ := strings.Cut(tc.room, "/")
			if v.method != tc.method || v.thread != thread || !strings.Contains(v.reply, `"message_id":24`) || !strings.Contains(v.markup, `"callback_data":"look"`) || v.name != tc.file || v.mime != tc.mime || !bytes.Equal(v.data, tc.data) {
				t.Errorf("附件、回复、按钮或话题不符：method=%s thread=%s reply=%s markup=%s name=%s mime=%s", v.method, v.thread, v.reply, v.markup, v.name, v.mime)
			}
			if tc.method == "sendSticker" && v.caption != "" || tc.method != "sendSticker" && (v.caption != "一只猫 来了" || !strings.Contains(v.entities, `"type":"bold"`)) {
				t.Errorf("附件说明不符：%q, %s", v.caption, v.entities)
			}
			if tc.companion {
				if v := take(); v.method != "sendMessage" || v.thread != thread || v.text != "一只猫 来了" || !strings.Contains(v.reply, `"message_id":77`) {
					t.Errorf("贴纸说明没有留在原话题：%+v", v)
				}
			}
			if len(requests) != 0 {
				t.Error("不应额外发送消息")
			}
		})
	}
	t.Run("超长动图说明不截断", func(t *testing.T) {
		long := strings.Repeat("喵", 1025)
		_, err := tg.send(t.Context(), outgoing{ChatOutgoing: protocol.ChatOutgoing{
			RoomID: "-100/9", ReplyTo: "24", Text: long, Image: dataURL("image/gif", gif),
		}})
		if err != nil || len(requests) != 2 {
			t.Fatalf("附件及说明应各发一次，发了 %d 次：%v", len(requests), err)
		}
		media, caption := <-requests, <-requests
		if media.method != "sendAnimation" || media.caption != "" || media.thread != "9" ||
			caption.method != "sendMessage" || caption.text != long || caption.thread != "9" || !strings.Contains(caption.reply, `"message_id":77`) {
			t.Fatal("超过 Telegram 的附件说明限制时，原文应作为同话题里回复附件的消息")
		}
	})
}
