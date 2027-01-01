package assistant

import (
	"bytes"
	"compress/zlib"
	"testing"
)

func TestPDFPages(t *testing.T) {
	var packed bytes.Buffer
	w := zlib.NewWriter(&packed)
	_, _ = w.Write([]byte("1 0 2 40 <</Kids[3 0 R]/Count 7/Type/Pages>> <</Type/Catalog>>"))
	_ = w.Close()
	compressed := "%PDF-1.7\n5 0 obj\n<</Type/ObjStm/N 2/First 8/Filter/FlateDecode>>\nstream\n" + packed.String() + "\nendstream"
	for name, c := range map[string]struct {
		data string
		want int
	}{
		"普通":      {"%PDF-1.4\n2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 12 >>\n<< /Type /Page >>", 12},
		"分了几层":    {"<</Type/Pages/Count 4/Parent 1 0 R>> <</Type/Pages/Count 9>>", 9},
		"压缩过":     {compressed, 7},
		"目录不是页面":  {"<< /Type /Outlines /Count 3 >>", 0},
		"不是 PDF":  {"你好", 0},
		"没有写完的压缩": {"<</Type/ObjStm>>\nstream\n\x78\x9c\x01", 0},
	} {
		if got := PDFPages([]byte(c.data)); got != c.want {
			t.Errorf("%s：得到 %d 页，应为 %d", name, got, c.want)
		}
	}
}
