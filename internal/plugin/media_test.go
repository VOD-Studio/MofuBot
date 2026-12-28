package plugin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/store"
)

func TestRemotePictures(t *testing.T) {
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/page":
			_, _ = w.Write([]byte("<html>"))
		case "/clip.wav":
			_, _ = w.Write([]byte("RIFF\x24\x00\x00\x00WAVEfmt "))
		default:
			_, _ = w.Write([]byte("GIF89a"))
		}
	}))
	defer s.Close()
	m := newMedia(t.TempDir())
	if _, err := m.remote(t.Context(), s.URL+"/a"); !errors.Is(err, store.ErrNotFound) || hits.Load() != 0 {
		t.Errorf("不连接内网：%v", err)
	}
	m.client = s.Client()
	for range 2 {
		if p, err := m.remote(t.Context(), s.URL+"/a"); err != nil || p.MIME != "image/gif" {
			t.Errorf("%+v %v", p, err)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("取过的不再取：%d", hits.Load())
	}
	if p, err := m.remote(t.Context(), s.URL+"/clip.wav"); err != nil || p.MIME != "audio/wav" {
		t.Errorf("应支持代理音频：%v %+v", err, p)
	}
	if _, err := m.remote(t.Context(), s.URL+"/page"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("不是媒体：%v", err)
	}
}
