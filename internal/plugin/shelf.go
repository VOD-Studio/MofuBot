package plugin

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	shelfKey = "plugin_shelf"
	// maxPinned 是后台侧栏最多直接显示几个应用。
	maxPinned = 3
	maxShelf  = 500
)

// Shelf 是插件带来的界面怎么摆。每一项写成“插件/界面”，旧写法的页面是“插件/pages/页面”。
type Shelf struct {
	// Order 是后台里应用的次序，没有列出的排在后面。
	Order []string `json:"order"`
	// Pinned 直接显示在侧栏，Hidden 收起来不列出。
	Pinned []string `json:"pinned"`
	Hidden []string `json:"hidden"`
	// Cards 是加到概览里的小组件。
	Cards []string `json:"cards"`
	// Closed 是不开放的应用，给用户、网站和聊天室看的都算。
	Closed []string `json:"closed"`
}

func (s *Shelf) lists() []*[]string {
	return []*[]string{&s.Order, &s.Pinned, &s.Hidden, &s.Cards, &s.Closed}
}

func (s *Shelf) copy() Shelf {
	out := *s
	for _, list := range out.lists() {
		*list = append([]string{}, *list...)
	}
	return out
}

// readShelf 读出保存的摆法。
func (m *Manager) readShelf(ctx context.Context) error {
	var s Shelf
	if err := m.db.Setting(ctx, shelfKey, &s); err != nil {
		return err
	}
	m.mu.Lock()
	m.shelf = s.copy()
	m.mu.Unlock()
	return nil
}

// Shelf 返回现在的摆法。
func (m *Manager) Shelf() Shelf {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.shelf.copy()
}

// Arrange 换成新的摆法，已经卸载的插件的不留。
func (m *Manager) Arrange(ctx context.Context, s Shelf) (Shelf, error) {
	m.change.Lock()
	defer m.change.Unlock()
	return m.arrange(ctx, s)
}

// arrange 同上，由调用方持有 change。
func (m *Manager) arrange(ctx context.Context, s Shelf) (Shelf, error) {
	s = s.copy()
	m.mu.Lock()
	for _, list := range s.lists() {
		seen := map[string]bool{}
		*list = slices.DeleteFunc(*list, func(v string) bool {
			id, _, ok := strings.Cut(v, "/")
			drop := !ok || seen[v] || m.items[id] == nil
			seen[v] = true
			return drop
		})
	}
	m.mu.Unlock()
	if len(s.Pinned) > maxPinned {
		return Shelf{}, fmt.Errorf("%w: 侧栏最多固定 %d 个", ErrInvalid, maxPinned)
	}
	for _, list := range s.lists() {
		if len(*list) > maxShelf {
			return Shelf{}, fmt.Errorf("%w: 列出的界面太多", ErrInvalid)
		}
	}
	if err := m.db.SetSetting(ctx, shelfKey, s); err != nil {
		return Shelf{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.shelf = s.copy()
	m.recheck()
	return s, nil
}

// closed 判断管理员有没有关掉一个给用户的界面，由调用方持有 mu。
func (m *Manager) closed(id string, u plugin.UIInfo) bool {
	return u.Audience != plugin.ForAdmin && slices.Contains(m.shelf.Closed, id+"/"+u.ID)
}
