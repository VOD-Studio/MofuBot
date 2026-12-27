package connect

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/outbound"
)

const (
	// maxLooked 是一个网页里最多看的图片数。
	maxLooked = assistant.MaxImages
	// minPicture 以下的多半是图标或占位。
	minPicture = 4 << 10
	// lookTimeout 限制取图和识别的时间，看不成时只用正文。
	lookTimeout = 40 * time.Second
)

// look 描述网页里的前几张图。没有打开、没有能看图的模型或取不到时返回空，不影响读正文。
func (o online) look(ctx context.Context, f *fetcher, addresses []string) string {
	if !o.config.Images || o.see == nil || len(addresses) == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, lookTimeout)
	defer cancel()
	found := make([]string, len(addresses))
	var wait sync.WaitGroup
	for i, address := range addresses {
		wait.Go(func() {
			image, err := f.picture(ctx, address)
			if err != nil {
				slog.Debug("没有取到网页里的图", "error", err)
			}
			found[i] = image
		})
	}
	wait.Wait()
	images := slices.DeleteFunc(found, func(s string) bool { return s == "" })
	if len(images) == 0 {
		return ""
	}
	text, err := o.see(ctx, o.siteID, images[:min(len(images), maxLooked)])
	if err != nil {
		slog.Warn("识别网页里的图失败", "error", err)
		return ""
	}
	return text
}

// picture 下载一张图片，返回 data URL。类型按内容判断，和网页一样只能取公开地址。
func (f *fetcher) picture(ctx context.Context, address string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", err
	}
	if req.URL.User != nil {
		return "", errors.New("地址不支持")
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/gif")
	resp, err := outbound.Do(f.client, req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("HTTP " + resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, assistant.MaxImageSize+1))
	if err != nil {
		return "", err
	}
	mime := http.DetectContentType(data)
	if len(data) < minPicture || len(data) > assistant.MaxImageSize || !slices.Contains([]string{"image/png", "image/jpeg", "image/webp", "image/gif"}, mime) {
		return "", errors.New("不是合适的图片")
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
