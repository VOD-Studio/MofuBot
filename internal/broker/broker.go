// Package broker 在 MofuBot 与网站之间传递调用请求和结果。
//
// 事件只在内存中排队且只投递一次：网站取走后即视为开始执行，断线或重启都不会
// 重发，以免同一写操作执行两次。调用记录另存数据库供审计。
package broker

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/VOD-Studio/mofubot/internal/store"
	"github.com/VOD-Studio/mofubot/protocol"
)

const (
	// callTimeout 是等待网站返回结果的时间。
	callTimeout = 60 * time.Second
	// confirmTimeout 是等待用户确认的最长时间。
	confirmTimeout = 10 * time.Minute
	queueSize      = 256
)

var (
	// ErrOffline 表示网站当前没有连接。
	ErrOffline = errors.New("网站当前没有连接到 MofuBot")
	// ErrTimeout 表示网站没有按时返回结果，写操作可能已经执行。
	ErrTimeout = errors.New("网站没有按时返回结果，操作是否完成未知")
	// ErrUnknownCall 表示调用不存在、已结束或不属于该站点。
	ErrUnknownCall = errors.New("调用不存在或已结束")
)

// Request 是一次待执行的调用。
type Request struct {
	SiteID    string
	Function  protocol.Function
	Arguments json.RawMessage
	Identity  string
	UserID    string
	// Asker 不为空时，网站发出确认卡片后调用就结束，用户的决定由 Decided 另行通知。
	// Person 是提出要求的人。
	Asker  *protocol.ChatAsker
	Person string
	// Images 随以 MofuBot 账号执行的调用一起交给网站。
	Images []string
	// OnConfirmation 在网站要求用户确认时触发。
	OnConfirmation func(protocol.Confirmation)
	// Page 不为空时由页面执行，事件交给它而不是网站队列。
	Page func(protocol.Call)
}

type pending struct {
	siteID string
	page   bool
	owner  string
	result chan protocol.CallResult
}

// order 是等着网站答复的一件事，例如提供一首歌。result 里是对应种类的结果。
type order struct {
	siteID string
	result chan any
}

type mailbox struct {
	events   chan protocol.Event
	lastPoll time.Time
	waiting  int
}

// Broker 管理全部站点的事件队列。
type Broker struct {
	// Decided 在聊天室里的人对确认卡片作出决定后调用，需要在开始服务之前设置。不能阻塞。
	Decided func(Ask, protocol.CallResult)

	db     *store.DB
	mu     sync.Mutex
	boxes  map[string]*mailbox
	calls  map[string]*pending
	orders map[string]*order
	newID  func() string
	now    func() time.Time
}

// New 创建调用队列。
func New(db *store.DB, newID func() string) *Broker {
	return &Broker{db: db, boxes: map[string]*mailbox{}, calls: map[string]*pending{}, orders: map[string]*order{}, newID: newID, now: time.Now}
}

func (b *Broker) box(siteID string) *mailbox {
	m := b.boxes[siteID]
	if m == nil {
		m = &mailbox{events: make(chan protocol.Event, queueSize)}
		b.boxes[siteID] = m
	}
	return m
}

// Online 判断网站是否正在或刚刚轮询过事件。
func (b *Broker) Online(siteID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	m := b.boxes[siteID]
	return m != nil && (m.waiting > 0 || b.now().Sub(m.lastPoll) < 45*time.Second)
}

// Poll 领取事件，没有事件时最多等待 wait。
func (b *Broker) Poll(ctx context.Context, siteID string, wait time.Duration, limit int) []protocol.Event {
	b.mu.Lock()
	m := b.box(siteID)
	m.waiting++
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		m.waiting--
		m.lastPoll = b.now()
		b.mu.Unlock()
	}()

	timer := time.NewTimer(min(max(wait, 0), protocol.MaxPollWait))
	defer timer.Stop()
	events := []protocol.Event{}
	select {
	case <-ctx.Done():
		return events
	case <-timer.C:
		return events
	case e := <-m.events:
		events = append(events, e)
	}
	for len(events) < limit {
		select {
		case e := <-m.events:
			events = append(events, e)
		default:
			return events
		}
	}
	return events
}

// Send 把一条聊天消息放进网站队列。
func (b *Broker) Send(siteID string, chat protocol.ChatOutgoing) error {
	return b.enqueue(siteID, protocol.Event{Type: protocol.EventChat, Chat: &chat})
}

// Introduce 请网站更换聊天账号的名字和头像。
func (b *Broker) Introduce(siteID string, profile protocol.Profile) error {
	return b.enqueue(siteID, protocol.Event{Type: protocol.EventProfile, Profile: &profile})
}

// 编号的前缀区分是哪一种答复。
const (
	songID   = "song_"
	grantsID = "grants_"
	roomID   = "room_"
)

// Song 向网站要一首歌的原曲，网站没有时结果里带着原因。
func (b *Broker) Song(ctx context.Context, siteID string, want protocol.SongRequest) (*protocol.SongResult, error) {
	want.ID, want.ExpiresAt = songID+b.newID(), b.now().Add(callTimeout).UTC()
	return await[protocol.SongResult](ctx, b, siteID, want.ID, protocol.Event{Type: protocol.EventSong, Song: &want})
}

// FinishSong 接收网站提供的原曲。
func (b *Broker) FinishSong(siteID, id string, r protocol.SongResult) error {
	return b.answer(siteID, id, songID, r)
}

// Grants 请网站查询或申请 MofuBot 在其他网站的权限，网站办不成时结果里带着原因。
func (b *Broker) Grants(ctx context.Context, siteID string, want protocol.GrantsRequest) (*protocol.GrantsResult, error) {
	want.ID, want.ExpiresAt = grantsID+b.newID(), b.now().Add(callTimeout).UTC()
	return await[protocol.GrantsResult](ctx, b, siteID, want.ID, protocol.Event{Type: protocol.EventGrants, Grants: &want})
}

// FinishGrants 接收网站对权限的答复。
func (b *Broker) FinishGrants(siteID, id string, r protocol.GrantsResult) error {
	return b.answer(siteID, id, grantsID, r)
}

// Room 问网站一个用户能不能看某个聊天室。
func (b *Broker) Room(ctx context.Context, siteID string, want protocol.RoomRequest) (*protocol.RoomResult, error) {
	want.ID, want.ExpiresAt = roomID+b.newID(), b.now().Add(callTimeout).UTC()
	return await[protocol.RoomResult](ctx, b, siteID, want.ID, protocol.Event{Type: protocol.EventRoom, Room: &want})
}

// FinishRoom 接收网站对聊天室的答复。
func (b *Broker) FinishRoom(siteID, id string, r protocol.RoomResult) error {
	return b.answer(siteID, id, roomID, r)
}

// await 把一件事交给网站，等到答复为止。
func await[T any](ctx context.Context, b *Broker, siteID, id string, e protocol.Event) (*T, error) {
	o := &order{siteID, make(chan any, 1)}
	b.mu.Lock()
	b.orders[id] = o
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.orders, id)
	}()
	if err := b.enqueue(siteID, e); err != nil {
		return nil, err
	}
	timer := time.NewTimer(callTimeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, ErrTimeout
	case r := <-o.result:
		found, ok := r.(T)
		if !ok {
			return nil, ErrUnknownCall
		}
		return &found, nil
	}
}

func (b *Broker) answer(siteID, id, prefix string, r any) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	o := b.orders[id]
	if o == nil || o.siteID != siteID || !strings.HasPrefix(id, prefix) {
		return ErrUnknownCall
	}
	delete(b.orders, id)
	o.result <- r
	return nil
}

func (b *Broker) enqueue(siteID string, e protocol.Event) error {
	if !b.Online(siteID) {
		return ErrOffline
	}
	b.mu.Lock()
	m := b.box(siteID)
	b.mu.Unlock()
	select {
	case m.events <- e:
		return nil
	default:
		return ErrOffline
	}
}

// Do 发出调用并等待最终结果。
func (b *Broker) Do(ctx context.Context, req Request) (*protocol.CallResult, error) {
	id := "call_" + b.newID()
	// 群里可能先发授权卡，再发本人确认卡，最后才有执行结果。
	p := &pending{siteID: req.SiteID, page: req.Page != nil, owner: req.UserID, result: make(chan protocol.CallResult, 3)}
	call := protocol.Call{ID: id, Function: req.Function.Name, Arguments: req.Arguments, Identity: req.Identity, Own: req.Function.Own, Asker: req.Asker, Images: req.Images, ExpiresAt: b.now().Add(callTimeout).UTC()}

	b.mu.Lock()
	b.calls[id] = p
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.calls, id)
		b.mu.Unlock()
	}()
	if err := b.logStart(ctx, id, req); err != nil {
		return nil, err
	}

	if req.Page != nil {
		call.Identity = ""
		req.Page(call)
	} else if err := b.enqueue(req.SiteID, protocol.Event{Type: protocol.EventCall, Call: &call}); err != nil {
		b.logFinish(id, "error", err.Error())
		return nil, err
	}

	timer := time.NewTimer(callTimeout)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			b.logFinish(id, "unknown", "调用方已取消")
			return nil, ctx.Err()
		case <-timer.C:
			b.logFinish(id, "unknown", ErrTimeout.Error())
			return nil, ErrTimeout
		case r := <-p.result:
			if r.Status == protocol.ResultConfirmation && req.Asker == nil {
				timer.Reset(min(time.Until(r.Confirmation.ExpiresAt)+10*time.Second, confirmTimeout))
				if req.OnConfirmation != nil {
					req.OnConfirmation(*r.Confirmation)
				}
				continue
			}
			if r.Status == protocol.ResultConfirmation {
				return &r, b.logAsk(id, req.SiteID, p, *r.Confirmation)
			}
			b.logFinish(id, string(r.Status), reason(r))
			if r.Status == protocol.ResultOK {
				slog.Info(fmt.Sprintf("用了“%s”", cmp.Or(req.Function.Title, req.Function.Name)), "site", req.SiteID)
			} else {
				slog.Warn(fmt.Sprintf("没能用“%s”", cmp.Or(req.Function.Title, req.Function.Name)), "site", req.SiteID, "error", reason(r))
			}
			return &r, nil
		}
	}
}

// Finish 接收网站回传的结果。
func (b *Broker) Finish(siteID, callID string, r protocol.CallResult) error {
	err := b.deliver(callID, r, func(p *pending) bool { return !p.page && p.siteID == siteID })
	if errors.Is(err, ErrUnknownCall) {
		return b.decide(siteID, callID, r)
	}
	return err
}

// FinishPage 接收页面回传的结果。只有发起调用的用户能回传，且页面不能要求确认。
func (b *Broker) FinishPage(siteID, owner, callID string, r protocol.CallResult) error {
	if r.Status == protocol.ResultConfirmation {
		return ErrUnknownCall
	}
	return b.deliver(callID, r, func(p *pending) bool { return p.page && p.siteID == siteID && p.owner == owner })
}

func (b *Broker) deliver(callID string, r protocol.CallResult, allowed func(*pending) bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.calls[callID]
	if p == nil || !allowed(p) {
		return ErrUnknownCall
	}
	select {
	case p.result <- r:
		return nil
	default:
		return ErrUnknownCall
	}
}

func (b *Broker) logStart(ctx context.Context, id string, req Request) error {
	args := string(req.Arguments)
	if args == "" {
		args = "{}"
	}
	var asker protocol.ChatAsker
	if req.Asker != nil {
		asker = *req.Asker
	}
	_, err := b.db.Write.ExecContext(ctx, `INSERT INTO call_log (id, site_id, function, user_id, risk, arguments, status, created_at, room_id, message_id, person, title) VALUES (?, ?, ?, ?, ?, ?, 'pending', ?, ?, ?, ?, ?)`,
		id, req.SiteID, req.Function.Name, req.UserID, string(req.Function.Risk), args, b.now().Unix(), asker.RoomID, asker.MessageID, req.Person, req.Function.Title)
	return err
}

// logFinish 用独立的 context，调用方取消后仍要留下审计结果。
func (b *Broker) logFinish(id, status, message string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := b.db.Write.ExecContext(ctx, `UPDATE call_log SET status = ?, message = ?, finished_at = ? WHERE id = ?`, status, message, b.now().Unix(), id); err != nil {
		slog.Error("写入调用审计失败", "call", id, "status", status, "error", err)
	}
}
