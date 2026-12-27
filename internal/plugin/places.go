package plugin

import (
	"context"
	"database/sql"
	"maps"
	"slices"

	"github.com/VOD-Studio/mofubot/internal/store"
)

// readOff 读出各个渠道关掉的插件。
func (m *Manager) readOff(ctx context.Context) error {
	type pair struct{ place, plugin string }
	list, err := store.Query(ctx, m.db.Read, func(r *sql.Rows) (v pair, err error) { return v, r.Scan(&v.place, &v.plugin) }, `SELECT place, plugin FROM plugin_places_off`)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range list {
		m.turn(v.place, v.plugin, false)
	}
	return nil
}

// turn 只改内存里的记录，由调用方持有 mu。
func (m *Manager) turn(place, id string, on bool) {
	if on {
		delete(m.off[place], id)
		return
	}
	if m.off[place] == nil {
		m.off[place] = map[string]bool{}
	}
	m.off[place][id] = true
}

// OffAt 返回渠道里关掉的插件，place 是网站或平台账号的编号。
func (m *Manager) OffAt(place string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string{}, slices.Sorted(maps.Keys(m.off[place]))...)
}

// TurnAt 在一个渠道里打开或关掉几个插件，其他渠道不变。关掉后它的命令、工具、钩子和界面在那里都不能用。
func (m *Manager) TurnAt(ctx context.Context, place string, ids []string, on bool) error {
	m.change.Lock()
	defer m.change.Unlock()
	for _, id := range ids {
		if _, err := m.get(id); err != nil {
			return err
		}
	}
	var known bool
	if err := m.db.Read.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sites WHERE id = ?1) OR EXISTS (SELECT 1 FROM platforms WHERE id = ?1)`, place).Scan(&known); err != nil {
		return err
	}
	if !known {
		return store.ErrNotFound
	}
	query := `INSERT OR IGNORE INTO plugin_places_off (place, plugin) VALUES (?, ?)`
	if on {
		query = `DELETE FROM plugin_places_off WHERE place = ? AND plugin = ?`
	}
	if err := m.db.Tx(ctx, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, query, place, id); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range ids {
		m.turn(place, id, on)
	}
	m.recheck()
	return nil
}
