package platform

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/VOD-Studio/mofubot/protocol"
)

func TestTelegramFiles(t *testing.T) {
	var sentFileName, sentCaption string
	var sentBytes []byte
	mux := http.NewServeMux()
	mux.HandleFunc("POST /botTOK/getFile", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in["file_id"] != "doc1" {
			t.Errorf("unexpected file_id: %q", in["file_id"])
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{"file_path":"docs/report.txt"}}`)
	})
	mux.HandleFunc("GET /file/botTOK/docs/report.txt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "hello telegram file")
	})
	mux.HandleFunc("POST /botTOK/sendDocument", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
		}
		sentCaption = r.FormValue("caption")
		f, hdr, err := r.FormFile("document")
		if err != nil {
			t.Errorf("FormFile: %v", err)
		} else {
			sentFileName = hdr.Filename
			sentBytes, _ = io.ReadAll(f)
			_ = f.Close()
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":77}}`)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	tg := newTelegram(map[string]string{"token": "TOK", "base_url": server.URL})
	tg.me = tgUser{ID: 99, Username: "mofubot"}

	raw := `{
		"message_id": 12,
		"date": 1767225600,
		"from": {"id": 1, "first_name": "Alice"},
		"chat": {"id": 1, "type": "private"},
		"caption": "看看这份报告",
		"document": {"file_id": "doc1", "file_size": 19, "file_name": "report.txt", "mime_type": "text/plain"}
	}`
	var m tgMessage
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	in, ok := tg.incoming(t.Context(), &m, true)
	if !ok || len(in.Message.Files) != 1 || in.Message.Text != "看看这份报告" {
		t.Fatalf("unexpected incoming: ok=%v msg=%+v", ok, in.Message)
	}
	name, mime, data, err := in.Message.Files[0].Decode()
	if err != nil || name != "report.txt" || mime != "text/plain" || string(data) != "hello telegram file" {
		t.Fatalf("decoded file mismatch: name=%q mime=%q data=%q err=%v", name, mime, data, err)
	}

	// 转发带文件的消息时，文件应随 Forward 传递。
	fwdRaw := `{
		"message_id": 13,
		"date": 1767225601,
		"from": {"id": 1, "first_name": "Alice"},
		"chat": {"id": 1, "type": "private"},
		"forward_origin": {"sender_user": {"id": 2, "first_name": "Bob"}},
		"document": {"file_id": "doc1", "file_size": 19, "file_name": "report.txt", "mime_type": "text/plain"}
	}`
	var fwd tgMessage
	if err := json.Unmarshal([]byte(fwdRaw), &fwd); err != nil {
		t.Fatal(err)
	}
	inFwd, ok := tg.incoming(t.Context(), &fwd, true)
	if !ok || len(inFwd.Message.Files) != 0 || len(inFwd.Message.Forward) != 1 || len(inFwd.Message.Forward[0].Files) != 1 {
		t.Fatalf("forwarded file mismatch: ok=%v msg=%+v", ok, inFwd.Message)
	}

	file := protocol.NewChatFile("summary.md", "text/markdown", []byte("# Done\n"))
	id, err := tg.send(context.Background(), outgoing{ChatOutgoing: protocol.ChatOutgoing{RoomID: "1", Text: "整理好了", File: &file}})
	if err != nil || id != "77" {
		t.Fatalf("sendDocument failed: id=%q err=%v", id, err)
	}
	if sentFileName != "summary.md" || sentCaption != "整理好了" || string(sentBytes) != "# Done\n" {
		t.Fatalf("uploaded document mismatch: name=%q caption=%q data=%q", sentFileName, sentCaption, sentBytes)
	}
}
