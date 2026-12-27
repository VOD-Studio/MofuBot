package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/internal/chat"
)

const maxDaily = 10000

// limit 返回平台账号给每人每天的上限，0 表示不限。
func (a Account) limit(use chat.Use) int {
	if use == chat.UsePicture {
		return a.DayPictures
	}
	return a.DayMessages
}

// UsedUp 见 chat.Outlet。
func (s *Service) UsedUp(ctx context.Context, room, person string, use chat.Use, day string) (bool, error) {
	r, _ := s.find(room)
	if r == nil {
		return false, nil
	}
	account, _ := r.view()
	limit := account.limit(use)
	if limit == 0 {
		return false, nil
	}
	var n int
	err := s.DB.Read.QueryRowContext(ctx, `SELECT uses FROM platform_uses WHERE platform_id = ? AND person = ? AND kind = ? AND day = ?`, account.ID, person, string(use), day).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return n >= limit, err
}

// Used 见 chat.Outlet。
func (s *Service) Used(ctx context.Context, room, person string, use chat.Use, day string) error {
	account, _, _ := strings.Cut(strings.TrimPrefix(room, chat.ExternalPrefix), ":")
	if _, err := s.DB.Write.ExecContext(ctx, `DELETE FROM platform_uses WHERE platform_id = ? AND day <> ?`, account, day); err != nil {
		return err
	}
	_, err := s.DB.Write.ExecContext(ctx, `INSERT INTO platform_uses (platform_id, person, kind, day, uses) SELECT id, ?, ?, ?, 1 FROM platforms WHERE id = ?
		ON CONFLICT (platform_id, person, kind) DO UPDATE SET uses = uses + 1`, person, string(use), day, account)
	return err
}
