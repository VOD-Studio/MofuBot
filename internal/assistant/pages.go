package assistant

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strconv"
)

const (
	// maxPageStreams 与 maxPageStream 限制为了数页数而解开的内容，防止特意构造的文件占满内存。
	maxPageStreams = 200
	maxPageStream  = 4 << 20
	maxPages       = 100000
)

var (
	pageTree     = regexp.MustCompile(`/Type\s*/Pages\b`)
	pageCount    = regexp.MustCompile(`/Count\s+(\d{1,6})\b`)
	objectStream = regexp.MustCompile(`/Type\s*/ObjStm\b[^>]*>>\s*stream\r?\n`)
)

// PDFPages 数出 PDF 一共有几页，数不出来时返回 0。
func PDFPages(data []byte) int {
	pages := treePages(data)
	if pages > 0 {
		return pages
	}
	// 较新的 PDF 把页面目录压缩在对象流里。
	for _, at := range objectStream.FindAllIndex(data, maxPageStreams) {
		r, err := zlib.NewReader(bytes.NewReader(data[at[1]:]))
		if err != nil {
			continue
		}
		// 读到一半出错时，已经解开的部分仍然能用。
		raw, _ := io.ReadAll(io.LimitReader(r, maxPageStream))
		pages = max(pages, treePages(raw))
	}
	return pages
}

// treePages 取页面目录里最大的页数，根节点的总是最大。
func treePages(data []byte) (most int) {
	for _, at := range pageTree.FindAllIndex(data, maxPageStreams) {
		// 同一个对象里 Count 可能写在 Type 的前面或后面。
		start := max(bytes.LastIndex(data[:at[0]], []byte("<<")), 0)
		end := len(data)
		if i := bytes.Index(data[at[1]:], []byte(">>")); i >= 0 {
			end = at[1] + i
		}
		if m := pageCount.FindSubmatch(data[start:end]); m != nil {
			if n, err := strconv.Atoi(string(m[1])); err == nil && n <= maxPages {
				most = max(most, n)
			}
		}
	}
	return most
}
