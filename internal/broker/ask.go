package broker

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/VOD-Studio/mofubot/protocol"
)

// Ask 是在聊天室里替人提出、由网站请有资格的用户决定的一件事。
type Ask struct {
	ID, SiteID, Function, Title string
	Arguments                   json.RawMessage
	RoomID, MessageID           string
	// Person 是提出要求的人。
	Person string
	// Approver 是由谁决定，为空时就是提出要求的人。
	Approver string
	// Status 为 ResultConfirmation 时还没有收到他的决定，Message 是没有办成的原因。
	Status               protocol.ResultStatus
	Message              string
	CreatedAt, ExpiresAt time.Time
}

// Waiting 表示卡片还有效，对方还没有决定。
func (a Ask) Waiting(now time.Time) bool {
	return a.Status == protocol.ResultConfirmation && now.Before(a.ExpiresAt)
}

// By 是写给模型看的决定者。
func (a Ask) By() string { return cmp.Or(a.Approver, "他") }

const askColumns = `id, site_id, function, title, arguments, room_id, message_id, person, approver, status, message, created_at, expires_at`

func scanAsk(row interface{ Scan(...any) error }) (a Ask, err error) {
	var args, status string
	var created, expires int64
	err = row.Scan(&a.ID, &a.SiteID, &a.Function, &a.Title, &args, &a.RoomID, &a.MessageID, &a.Person, &a.Approver, &status, &a.Message, &created, &expires)
	a.Arguments, a.Status, a.CreatedAt, a.ExpiresAt = json.RawMessage(args), protocol.ResultStatus(status), time.Unix(created, 0), time.Unix(expires, 0)
	return a, err
}

// Asks 返回 since 之后在一个聊天室里请人确认过的事，旧的在前。
func (b *Broker) Asks(ctx context.Context, siteID, roomID string, since time.Time) ([]Ask, error) {
	rows, err := b.db.Read.QueryContext(ctx, `SELECT `+askColumns+` FROM call_log WHERE site_id = ? AND room_id = ? AND room_id <> '' AND expires_at > 0 AND created_at >= ? ORDER BY created_at, rowid`, siteID, roomID, since.Unix())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Ask
	for rows.Next() {
		a, err := scanAsk(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// logAsk 记下卡片已经发出。对方可能在这之前就作出了决定，那个结果已经在 p 里。
func (b *Broker) logAsk(id, siteID string, p *pending, c protocol.Confirmation) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := b.db.Write.ExecContext(ctx, `UPDATE call_log SET status = ?, expires_at = ?, approver = ?, confirmation_id = ? WHERE id = ?`, string(protocol.ResultConfirmation), c.ExpiresAt.Unix(), c.Approver, c.ID, id); err != nil {
		return err
	}
	// 队列排空再切换到写库，避免新收到的最终结果越过已排队的换卡回执。
	for {
		b.mu.Lock()
		if len(p.result) == 0 {
			delete(b.calls, id)
			b.mu.Unlock()
			return nil
		}
		result := <-p.result
		b.mu.Unlock()
		if err := b.decide(siteID, id, result); err != nil && !errors.Is(err, ErrUnknownCall) {
			return err
		}
	}
}

// decide 记下对方的决定，每张卡片只有一次。
func (b *Broker) decide(siteID, id string, r protocol.CallResult) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if r.Status == protocol.ResultConfirmation {
		// 授权只是放行。网站可再发一张给本人或他人的操作确认卡，不重新投递调用。
		c := r.Confirmation
		if c == nil || !c.ExpiresAt.After(b.now()) {
			return ErrUnknownCall
		}
		row := b.db.Write.QueryRowContext(ctx, `UPDATE call_log SET approver = ?, expires_at = ?, confirmation_id = ?, confirmation_advanced = 1
			WHERE id = ? AND site_id = ? AND room_id <> '' AND status = ? AND approver <> '' AND confirmation_advanced = 0 AND confirmation_id <> ? RETURNING id`,
			c.Approver, c.ExpiresAt.Unix(), c.ID, id, siteID, string(protocol.ResultConfirmation), c.ID)
		err := row.Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnknownCall
		}
		return err
	}
	a, err := scanAsk(b.db.Write.QueryRowContext(ctx, `UPDATE call_log SET status = ?, message = ?, finished_at = ? WHERE id = ? AND site_id = ? AND room_id <> '' AND status = ? RETURNING `+askColumns,
		string(r.Status), reason(r), b.now().Unix(), id, siteID, string(protocol.ResultConfirmation)))
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUnknownCall
	}
	if err != nil {
		return err
	}
	if b.Decided != nil {
		b.Decided(a, r)
	}
	return nil
}

func reason(r protocol.CallResult) string {
	if r.Error == nil {
		return ""
	}
	return r.Error.Message
}
