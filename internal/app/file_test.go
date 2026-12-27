package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/protocol"
)

func TestWindowFiles(t *testing.T) {
	h := newHarness(t)
	alice := h.user("alice")

	var cfg struct {
		Files       int `json:"files"`
		MaxFileSize int `json:"max_file_size"`
	}
	if err := json.NewDecoder(alice.request("GET", "/config", nil).Body).Decode(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Files != assistant.MaxFiles || cfg.MaxFileSize != protocol.MaxFileSize {
		t.Fatalf("窗口文件配置不符：%+v", cfg)
	}

	mdFile := protocol.NewChatFile("notes.md", "text/markdown", []byte("# Checklist\n- water plants\n"))
	pdfBytes := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	pdfFile := protocol.NewChatFile("manual.pdf", "application/pdf", pdfBytes)

	send := func(u as, conversation, text string, files ...protocol.ChatFile) (string, int) {
		t.Helper()
		r := u.request("POST", "/messages", map[string]any{"conversation_id": conversation, "text": text, "files": files})
		defer func() { _ = r.Body.Close() }()
		body, _ := io.ReadAll(r.Body)
		id := regexp.MustCompile(`"conversation_id":"([^"]+)"`).FindSubmatch(body)
		if id == nil {
			return "", r.StatusCode
		}
		return string(id[1]), r.StatusCode
	}

	if _, code := send(h.guest("a"), "", "看看", mdFile); code != http.StatusBadRequest {
		t.Fatalf("访客不能发文件：%d", code)
	}
	if _, code := send(alice, "", "看看", protocol.ChatFile{Name: "bad.txt", Data: "https://example.com/a"}); code != http.StatusBadRequest {
		t.Fatalf("非 data URL 应拒绝：%d", code)
	}
	if _, code := send(alice, "", "看看", mdFile, mdFile, mdFile, mdFile, mdFile); code != http.StatusBadRequest {
		t.Fatalf("超过数量上限应拒绝：%d", code)
	}

	h.model.reply("简短概括", "一份植物养护手册")
	h.model.script(reply{text: "收到，记得给植物浇水"})
	convID, code := send(alice, "", "帮我看看这两个文件", mdFile, pdfFile)
	if code != http.StatusOK || convID == "" {
		t.Fatalf("发送文件失败：code=%d conv=%q", code, convID)
	}
	seen := h.model.lastMessages()
	if !strings.Contains(seen, "water plants") || !strings.Contains(seen, pdfFile.Data) {
		t.Fatalf("模型没有同时看到提取的文本和原生 PDF：%s", seen)
	}

	messages, err := h.app.Assistant.Messages(t.Context(), convID, 10)
	if err != nil || len(messages) < 2 {
		t.Fatalf("消息未保存：%v %+v", err, messages)
	}
	if len(messages[0].Data.Files) != 2 {
		t.Fatalf("用户消息未保存文件附件：%+v", messages[0].Data.Files)
	}
	fileID := messages[0].Data.Files[1].Path[strings.LastIndex(messages[0].Data.Files[1].Path, "/")+1:]
	resp := alice.request("GET", "/files/"+fileID, nil)
	got, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Equal(got, pdfBytes) || resp.Header.Get("Cache-Control") != "no-store" || !strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("本人应能按附件下载文件：status=%d ct=%q cd=%q cc=%q", resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Content-Disposition"), resp.Header.Get("Cache-Control"))
	}
	for name, u := range map[string]as{"别的用户": h.user("bob"), "访客": h.guest("a")} {
		if code := u.request("GET", "/files/"+fileID, nil).StatusCode; code != http.StatusNotFound {
			t.Errorf("%s不应能下载文件：%d", name, code)
		}
	}
	for _, address := range []string{h.url + "/v1/widget/" + h.siteID + "/files/" + fileID, h.url + messages[0].Data.Files[1].Path} {
		r, err := http.Get(address)
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusUnauthorized && r.StatusCode != http.StatusNotFound {
			t.Errorf("未认证不应下载文件：%d", r.StatusCode)
		}
	}

	// 机器人通过 mofu_send_file 现场生成并发送文件。
	h.model.script(
		reply{tools: []toolUse{{"mofu_send_file", `{"name":"summary.csv","content":"item,done\nwater,yes\n"}`}}},
		reply{text: "整理成表格发给你了"},
	)
	done := last(t, alice.say(convID, "导出成 csv 文件发给我", nil), assistant.EventDone)
	if done.Data == nil || len(done.Data.Files) != 1 || done.Data.Files[0].Name != "summary.csv" {
		t.Fatalf("回答未附带生成的文件：%+v", done.Data)
	}
	genID := done.Data.Files[0].Path[strings.LastIndex(done.Data.Files[0].Path, "/")+1:]
	dl := alice.request("GET", "/files/"+genID, nil)
	csvBytes, _ := io.ReadAll(dl.Body)
	_ = dl.Body.Close()
	if dl.StatusCode != http.StatusOK || string(csvBytes) != "item,done\nwater,yes\n" {
		t.Fatalf("下载生成文件失败：status=%d body=%q", dl.StatusCode, csvBytes)
	}
}

func TestChatRoomFiles(t *testing.T) {
	r := newChatRoom(t)
	r.site.Hello.Files = true

	config, err := r.app.Assistant.Settings.Get(t.Context(), r.siteID)
	if err != nil {
		t.Fatal(err)
	}
	config.Chat.Frequency = 0
	if err := r.app.Assistant.Settings.Save(t.Context(), r.siteID, config); err != nil {
		t.Fatal(err)
	}

	// 先发文件不 @，随后别人 @ 机器人追问并要求导出文件。
	spec := protocol.NewChatFile("spec.md", "text/markdown", []byte("release-version: 2.5.0\n"))
	r.say("小红", "这是版本说明", func(m *protocol.ChatMessage) { m.Files = []protocol.ChatFile{spec} })
	r.quiet()

	r.model.script(
		reply{tools: []toolUse{{"mofu_send_file", `{"name":"version.json","content":"{\"version\":\"2.5.0\"}\n"}`}}},
		reply{text: "版本是 2.5.0，已导出 JSON 文件"},
	)
	r.say("小明", "把版本号导出成 json 文件发群里", mention)
	first := r.next()
	if !strings.Contains(first.Text, "2.5.0") {
		t.Fatalf("应先发文字回复：%+v", first)
	}
	second := r.next()
	if second.File == nil {
		t.Fatalf("未发出聊天室文件：%+v", second)
	}
	name, _, data, err := second.File.Decode()
	if err != nil || name != "version.json" || string(data) != "{\"version\":\"2.5.0\"}\n" {
		t.Fatalf("聊天室发出的文件内容不符：name=%q data=%q err=%v", name, data, err)
	}
	if seen := r.model.lastMessages(); !strings.Contains(seen, "release-version: 2.5.0") {
		t.Fatalf("对话模型没有看到前面发的文件内容：%s", seen)
	}

	// 开放工作区文件后，机器人可以通过 mofu_send_local_file 发送服务器工作区文件。
	if code := r.admin("PUT", "files/content?path=%E5%B7%A5%E4%BD%9C%E5%8C%BA/guide.txt", []byte("server workspace guide"), nil); code != http.StatusNoContent {
		t.Fatalf("上传工作区文件失败：%d", code)
	}
	if code := r.admin("PUT", "files", []byte(`{"enabled":true,"access":"all","rooms":["*"]}`), nil); code != http.StatusOK {
		t.Fatalf("开启工作区文件能力失败：%d", code)
	}
	r.model.script(
		reply{tools: []toolUse{{"mofu_send_local_file", `{"path":"工作区/guide.txt"}`}}},
		reply{text: "发给你啦"},
	)
	r.say("小明", "把工作区里的 guide.txt 发过来", mention)
	_ = r.next()
	third := r.next()
	if third.File == nil {
		t.Fatalf("未发出工作区文件：%+v", third)
	}
	name, _, data, err = third.File.Decode()
	if err != nil || name != "guide.txt" || string(data) != "server workspace guide" {
		t.Fatalf("工作区文件内容不符：name=%q data=%q err=%v", name, data, err)
	}
}
