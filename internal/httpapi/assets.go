package httpapi

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

// asset 是一个静态文件。内嵌的文件没有修改时间，靠内容的摘要判断浏览器里的是不是最新。
type asset struct {
	name string
	etag string
	data []byte
	// zipped 是压缩后的内容，图片和字体这类压不小的为空。
	zipped []byte
}

// assets 提供静态文件。压缩和计算摘要只在第一次用到时做一次。
type assets struct {
	files fs.FS
	ready sync.Map // 文件名对应 func() *asset
}

func (a *assets) find(name string) *asset {
	load, _ := a.ready.LoadOrStore(name, sync.OnceValue(func() *asset { return readAsset(a.files, name) }))
	return load.(func() *asset)()
}

func readAsset(files fs.FS, name string) *asset {
	data, err := fs.ReadFile(files, name)
	if err != nil {
		return nil
	}
	sum := sha256.Sum256(data)
	out := &asset{name: name, etag: hex.EncodeToString(sum[:16]), data: data}
	switch path.Ext(name) {
	case ".js", ".css", ".html", ".svg", ".json":
		var buf bytes.Buffer
		w, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = w.Write(data)
		_ = w.Close()
		if buf.Len() < len(data) {
			out.zipped = buf.Bytes()
		}
	}
	return out
}

// serve 输出 name，浏览器里的还是最新时只回 304。
func (a *assets) has(name string) bool {
	info, err := fs.Stat(a.files, name)
	return err == nil && !info.IsDir()
}

func (a *assets) serve(w http.ResponseWriter, r *http.Request, name string) {
	// 只缓存真实存在的文件，否则随便请求不存在的地址就能占满内存。
	if !a.has(name) {
		w.Header().Del("Cache-Control")
		http.NotFound(w, r)
		return
	}
	file := a.find(name)
	if file == nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	data, etag := file.data, file.etag
	if file.zipped != nil {
		w.Header().Add("Vary", "Accept-Encoding")
		if acceptsGzip(r) {
			w.Header().Set("Content-Encoding", "gzip")
			data, etag = file.zipped, etag+"-gz"
		}
	}
	w.Header().Set("ETag", `"`+etag+`"`)
	http.ServeContent(w, r, file.name, time.Time{}, bytes.NewReader(data))
}

func acceptsGzip(r *http.Request) bool {
	for item := range strings.SplitSeq(r.Header.Get("Accept-Encoding"), ",") {
		name, weight, _ := strings.Cut(strings.TrimSpace(item), ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			q := strings.TrimPrefix(strings.ReplaceAll(weight, " ", ""), "q=")
			return strings.Trim(q, "0.") != "" || q == ""
		}
	}
	return false
}
