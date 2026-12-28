// Package adminlook 保存后台自己的外观。整个 MofuBot 只有一份，和各个网站的聊天窗口无关。
package adminlook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/internal/stylesheet"
)

// ErrInvalid 表示外观的内容不合法。
var ErrInvalid = errors.New("后台外观无效")

const (
	key        = "admin_look"
	maxOptions = 16 << 10
	maxCSS     = 64 << 10
	maxBase    = 16 << 10
	// 展开后带着 Tailwind 的初值，比原文长。
	maxStyle = 192 << 10
)

// Look 是后台的外观。选项由后台自己解释，服务端只检查会发到页面上的两份 CSS。
type Look struct {
	Options json.RawMessage `json:"options"`
	// CSS 是管理员写的原文，Style 由它展开。
	CSS string `json:"css"`
	// Base 由选项写成，只有变量和少数几条规则，插件的应用和独立前端也用它。
	Base  string `json:"base"`
	Style string `json:"style"`
}

// Service 读写后台的外观。
type Service struct{ db *store.DB }

// New 创建服务。
func New(db *store.DB) *Service { return &Service{db} }

// Get 读取外观，没有保存过时都是空的。
func (s *Service) Get(ctx context.Context) (Look, error) {
	v := Look{Options: json.RawMessage("{}")}
	return v, s.db.Setting(ctx, key, &v)
}

// Save 检查并保存外观。
func (s *Service) Save(ctx context.Context, v Look) error {
	var options map[string]any
	if len(v.Options) > maxOptions || json.Unmarshal(v.Options, &options) != nil || options == nil {
		return fmt.Errorf("%w: 选项无法识别", ErrInvalid)
	}
	if len(v.CSS) > maxCSS || len(v.Style) > maxStyle || len(v.Base) > maxBase {
		return fmt.Errorf("%w: 自定义 CSS 太长了", ErrInvalid)
	}
	for _, css := range []string{v.Base, v.Style} {
		if err := stylesheet.Check(css); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
	}
	return s.db.SetSetting(ctx, key, v)
}
