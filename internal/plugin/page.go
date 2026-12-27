package plugin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

// ErrSilent 表示插件没有运行，或者没有在时限内答复。
var ErrSilent = errors.New("插件没有回应")

const (
	pageTimeout = 20 * time.Second
	minRefresh  = 5
	// 后台一次画出来的内容有限，超出的不显示。
	maxSections = 24
	maxItems    = 500
)

// Page 向插件索取一个页面的内容。写了 Action 时先执行这个按钮，再返回执行后的页面。
func (m *Manager) Page(ctx context.Context, id string, p plugin.PageParams) (plugin.Page, error) {
	i, err := m.get(id)
	if err != nil {
		return plugin.Page{}, err
	}
	if !slices.ContainsFunc(i.manifest.Pages, func(v plugin.PageInfo) bool { return v.ID == p.Page }) {
		return plugin.Page{}, fmt.Errorf("%w: 插件没有这个页面", ErrInvalid)
	}
	m.mu.Lock()
	running := active{id: id, name: i.manifest.Name, process: i.process}
	m.mu.Unlock()
	if running.process == nil {
		return plugin.Page{}, ErrSilent
	}
	method := plugin.MethodPage
	if p.Action != "" {
		method = plugin.MethodAct
	}
	var out plugin.Page
	if err := running.call(ctx, pageTimeout, method, p, &out); err != nil {
		if e, ok := errors.AsType[*rpc.Error](err); ok {
			return plugin.Page{}, fmt.Errorf("%w: %s", ErrInvalid, cmp.Or(e.Message, "没有说明原因"))
		}
		slog.Warn("插件的页面没有回应", "plugin", id, "page", p.Page, "error", err)
		return plugin.Page{}, ErrSilent
	}
	return tidy(id, out), nil
}

// tidy 去掉后台显示不了的内容。
func tidy(id string, p plugin.Page) plugin.Page {
	p.Sections = append([]plugin.Section{}, p.Sections[:min(len(p.Sections), maxSections)]...)
	for i := range p.Sections {
		s := &p.Sections[i]
		s.Items = s.Items[:min(len(s.Items), maxItems)]
		if problem := unusable(s.Image); s.Image != "" && problem != "" {
			slog.Warn("插件页面里的图片不能用", "plugin", id, "reason", problem)
			s.Image = ""
		}
		s.Fields = slices.DeleteFunc(s.Fields, func(f plugin.ConfigField) bool { return f.Key == "" || !slices.Contains(configTypes, f.Type) })
	}
	if p.Refresh != 0 {
		p.Refresh = max(p.Refresh, minRefresh)
	}
	return p
}
