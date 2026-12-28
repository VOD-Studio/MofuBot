package assistant

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/llm"
)

func makeZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInspectFileKinds(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		got := InspectFile("notes.md", "application/octet-stream", []byte("# 标题\n你好世界"))
		if got.Kind != FileText || got.MIME != "text/markdown" || !strings.Contains(got.Text, "你好世界") {
			t.Fatalf("unexpected: %+v", got)
		}
	})

	t.Run("pdf", func(t *testing.T) {
		got := InspectFile("report.pdf", "application/octet-stream", []byte("%PDF-1.7\nbody"))
		if got.Kind != FileNative || got.MIME != "application/pdf" || !strings.HasPrefix(got.DataURL, "data:application/pdf;base64,") {
			t.Fatalf("unexpected: %+v", got)
		}
	})

	t.Run("docx", func(t *testing.T) {
		raw := makeZip(t, map[string]string{
			"word/document.xml": `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>合同正文</w:t></w:r></w:p><w:p><w:r><w:t>第二段</w:t></w:r></w:p></w:body></w:document>`,
		})
		got := InspectFile("contract.docx", "", raw)
		if got.Kind != FileText || !strings.Contains(got.Text, "合同正文") || !strings.Contains(got.Text, "第二段") {
			t.Fatalf("unexpected docx: %+v", got)
		}
	})

	t.Run("xlsx", func(t *testing.T) {
		raw := makeZip(t, map[string]string{
			"xl/sharedStrings.xml":     `<sst><si><t>商品</t></si><si><t>苹果</t></si></sst>`,
			"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c t="s"><v>0</v></c><c><v>10</v></c></row><row><c t="s"><v>1</v></c><c><v>25</v></c></row></sheetData></worksheet>`,
		})
		got := InspectFile("sales.xlsx", "", raw)
		if got.Kind != FileText || !strings.Contains(got.Text, "商品\t10") || !strings.Contains(got.Text, "苹果\t25") {
			t.Fatalf("unexpected xlsx: %+v", got)
		}
	})

	t.Run("pptx", func(t *testing.T) {
		raw := makeZip(t, map[string]string{
			"ppt/slides/slide1.xml": `<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:p><a:r><a:t>项目总结</a:t></a:r></a:p></p:sld>`,
		})
		got := InspectFile("deck.pptx", "", raw)
		if got.Kind != FileText || !strings.Contains(got.Text, "项目总结") {
			t.Fatalf("unexpected pptx: %+v", got)
		}
	})

	t.Run("zip", func(t *testing.T) {
		raw := makeZip(t, map[string]string{"a.txt": "hello", "dir/b.json": "{}"})
		got := InspectFile("bundle.zip", "", raw)
		if got.Kind != FileText || !strings.Contains(got.Text, "a.txt") || !strings.Contains(got.Text, "dir/b.json") {
			t.Fatalf("unexpected zip: %+v", got)
		}
	})

	t.Run("image", func(t *testing.T) {
		png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
		got := InspectFile("pic.png", "application/octet-stream", png)
		if got.Kind != FileImage || got.MIME != "image/png" {
			t.Fatalf("unexpected image: %+v", got)
		}
	})

	t.Run("audio", func(t *testing.T) {
		got := InspectFile("memo.mp3", "application/octet-stream", []byte("ID3\x03\x00\x00"))
		if got.Kind != FileAudio || got.MIME != "audio/mpeg" {
			t.Fatalf("unexpected audio: %+v", got)
		}
	})

	t.Run("binary", func(t *testing.T) {
		got := InspectFile("blob.bin", "", []byte{0, 1, 2, 3, 4, 5})
		if got.Kind != FileBinary {
			t.Fatalf("unexpected binary: %+v", got)
		}
	})
}

func TestStripNativeFiles(t *testing.T) {
	msgs := []llm.Message{{
		Role: llm.RoleUser,
		Parts: []llm.Part{
			{File: &llm.File{Name: "a.pdf", Data: "data:application/pdf;base64,JVBERg=="}},
			{Text: "帮我总结"},
		},
	}}
	if !hasNativeFiles(msgs) {
		t.Fatal("expected hasNativeFiles true")
	}
	stripped := stripNativeFiles(msgs)
	if hasNativeFiles(stripped) {
		t.Fatal("expected hasNativeFiles false after strip")
	}
	if !strings.Contains(stripped[0].Text(), "a.pdf") || !strings.Contains(stripped[0].Text(), "帮我总结") {
		t.Fatalf("unexpected stripped text: %q", stripped[0].Text())
	}
}

func TestSendFileToolArchiveAndWantsFile(t *testing.T) {
	for _, msg := range []string{"发个 html 文件给我", "写个小游戏做成附件发过来", "导出成 zip 压缩包"} {
		if !wantsFile.MatchString(msg) {
			t.Errorf("wantsFile 应匹配 %q", msg)
		}
	}

	var gotName, gotMIME string
	var gotData []byte
	r := &run{
		scope: Scope{
			AddFile: func(_ context.Context, name, mime string, data []byte) error {
				gotName, gotMIME, gotData = name, mime, data
				return nil
			},
		},
	}
	tool := r.sendFileTool()
	if _, err := tool.Run(t.Context(), []byte(`{"name":"demo.html","content":"<h1>Hi</h1>","archive":true}`)); err != nil {
		t.Fatalf("sendFileTool archive 失败：%v", err)
	}
	if gotName != "demo.zip" || gotMIME != "application/zip" {
		t.Fatalf("期望打包为 demo.zip，实际 name=%q mime=%q", gotName, gotMIME)
	}
	zr, err := zip.NewReader(bytes.NewReader(gotData), int64(len(gotData)))
	if err != nil || len(zr.File) != 1 || zr.File[0].Name != "demo.html" {
		t.Fatalf("zip 内容不符：err=%v files=%+v", err, zr)
	}

	// 模型把文件名直接写成 .zip 且开启 archive 时，依然必须打包为合法 zip。
	if _, err := tool.Run(t.Context(), []byte(`{"name":"project.zip","content":"hello","archive":true}`)); err != nil {
		t.Fatalf("sendFileTool project.zip 失败：%v", err)
	}
	if gotName != "project.zip" || gotMIME != "application/zip" {
		t.Fatalf("期望保持 project.zip，实际 name=%q mime=%q", gotName, gotMIME)
	}
	zr2, err := zip.NewReader(bytes.NewReader(gotData), int64(len(gotData)))
	if err != nil || len(zr2.File) != 1 || zr2.File[0].Name != "project.txt" {
		t.Fatalf("project.zip 内容不符：err=%v files=%+v", err, zr2)
	}
}
