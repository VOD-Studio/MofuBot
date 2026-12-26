package site

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

// Asked 是一次授权申请，AnsweredAt 为零表示站长还没有答复。
type Asked struct {
	protocol.GrantRequest
	AnsweredAt time.Time `json:"answered_at,omitzero"`
}

// Waiting 表示还在等站长答复。
func (a *Asked) Waiting() bool { return a != nil && a.AnsweredAt.IsZero() }

// Grants 返回站长现在授权的功能，以及最近一次申请，没有申请过时为 nil。
func (s *Service) Grants(ctx context.Context, siteID string) (protocol.Grants, *Asked, error) {
	return readGrants(s.db.Read.QueryRowContext(ctx, `SELECT grants, grant_request FROM sites WHERE id = ?`, siteID))
}

func readGrants(row *sql.Row) (g protocol.Grants, asked *Asked, err error) {
	var granted, request string
	if err := row.Scan(&granted, &request); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = store.ErrNotFound
		}
		return g, nil, err
	}
	if err := json.Unmarshal([]byte(granted), &g); err != nil || request == "" {
		return g, nil, err
	}
	asked = &Asked{}
	return g, asked, json.Unmarshal([]byte(request), asked)
}

// SetGrants 用网站提交的授权整体替换旧的。答复的是最近一次申请时，记下答复的时间。
func (s *Service) SetGrants(ctx context.Context, siteID string, g protocol.Grants) error {
	if len(g.Functions) > protocol.MaxFunctions {
		return fmt.Errorf("%w: 最多授权 %d 项功能", ErrInvalid, protocol.MaxFunctions)
	}
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		_, asked, err := readGrants(tx.QueryRowContext(ctx, `SELECT grants, grant_request FROM sites WHERE id = ?`, siteID))
		if err != nil {
			return err
		}
		if asked.Waiting() && asked.ID == g.Answered {
			asked.AnsweredAt = s.now().UTC().Truncate(time.Second)
			if err := saveAsked(ctx, tx, siteID, asked); err != nil {
				return err
			}
		}
		data, err := json.Marshal(g)
		if err != nil {
			return err
		}
		return affected(tx.ExecContext(ctx, `UPDATE sites SET grants = ? WHERE id = ?`, string(data), siteID))
	})
}

// SetAsked 记下最近一次申请，nil 表示没有申请过。
func (s *Service) SetAsked(ctx context.Context, siteID string, asked *Asked) error {
	return s.db.Tx(ctx, func(tx *sql.Tx) error { return saveAsked(ctx, tx, siteID, asked) })
}

func saveAsked(ctx context.Context, tx *sql.Tx, siteID string, asked *Asked) error {
	data := []byte{}
	if asked != nil {
		var err error
		if data, err = json.Marshal(asked); err != nil {
			return err
		}
	}
	return affected(tx.ExecContext(ctx, `UPDATE sites SET grant_request = ? WHERE id = ?`, string(data), siteID))
}
