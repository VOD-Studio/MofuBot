package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/VOD-Studio/mofubot/internal/rpc"
)

// 数据归谁。除了 PerPlugin，归属都由 MofuBot 按正在处理的这次调用决定，插件不能指定别人。
const (
	// PerPlugin 是插件自己的数据，随时可以读写。
	PerPlugin = "plugin"
	PerSite   = "site"
	// PerRoom 只能在聊天室里使用。
	PerRoom = "room"
	// PerUser 是说话的人自己的数据，在窗口和聊天室里是同一份。
	PerUser = "user"
	// PerPersona 是某个角色在当前网站的数据，使用稳定的人设编号，改名后不漂移。
	PerPersona = "persona"
)

// CodeConflict 表示数据在读取之后被别处改过。
const CodeConflict = -32010

// ErrConflict 表示数据在读取之后被别处改过，重新读一次再写。
var ErrConflict = errors.New("数据已经被改过")

// Owner 指明是哪个网站的谁，或哪个聊天室。
type Owner struct {
	SiteID string `json:"site_id"`
	ID     string `json:"id,omitempty"`
}

// StorageRef 说明读写谁的数据。
type StorageRef struct {
	// Call 是 Scope.Call，除了 PerPlugin 都要带上。
	Call  string `json:"call,omitempty"`
	Scope string `json:"scope"`
	// Owner 只在更新数据格式时可以填，其他时候填了会被拒绝。
	Owner *Owner `json:"owner,omitempty"`
}

// StorageGetParams 是 storage/get 的参数。
type StorageGetParams struct {
	StorageRef
	Collection string `json:"collection"`
	Key        string `json:"key"`
}

// StorageGetResult 是 storage/get 的结果，没有时 Entry 为空。
type StorageGetResult struct {
	Entry *StorageEntry `json:"entry,omitempty"`
}

// StorageEntry 是一条数据。
type StorageEntry struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
	// Rev 每次写入都会变大，写回时用它确认没有被别处改过。
	Rev int64 `json:"rev"`
	// Owner 只在读取所有人的数据时返回。
	Owner *Owner `json:"owner,omitempty"`
}

// StorageListParams 是 storage/list 的参数，结果按 Key 从小到大排列。
type StorageListParams struct {
	StorageRef
	Collection string `json:"collection"`
	Prefix     string `json:"prefix,omitempty"`
	// Limit 默认 100，最大 500。
	Limit int `json:"limit,omitempty"`
	// After 是上一页的 Next。
	After string `json:"after,omitempty"`
	// All 列出所有归属的数据，不用带 Call。Scope 是 PerUser 时需要 users.read 权限。
	All bool `json:"all,omitempty"`
}

// StorageListResult 是 storage/list 的结果，Next 为空表示没有更多了。
type StorageListResult struct {
	Entries []StorageEntry `json:"entries"`
	Next    string         `json:"next,omitempty"`
}

// StorageWriteParams 是 storage/write 的参数。其中一项写不了时全部不写。
type StorageWriteParams struct {
	StorageRef
	Writes []StorageWrite `json:"writes"`
}

// StorageWrite 是一项改动，Value 为空表示删除。
type StorageWrite struct {
	Collection string          `json:"collection"`
	Key        string          `json:"key"`
	Value      json.RawMessage `json:"value,omitempty"`
	// Rev 不为空时，只在现在的 Rev 与它相同时才写，0 表示还没有这一条。
	Rev *int64 `json:"rev,omitempty"`
}

type callKey struct{}

// during 让处理这次调用时的读写自动带上它的归属。
func during(ctx context.Context, s Scope) context.Context {
	return context.WithValue(ctx, callKey{}, s.Call)
}

func (h *Host) storage(ctx context.Context, method string, ref *StorageRef, params, out any) error {
	if ref.Call == "" && ref.Scope != PerPlugin && ref.Owner == nil {
		ref.Call, _ = ctx.Value(callKey{}).(string)
	}
	err := h.conn.Call(ctx, method, params, out)
	if e, ok := errors.AsType[*rpc.Error](err); ok && e.Code == CodeConflict {
		return ErrConflict
	}
	return err
}

// StorageGet 读取一条数据。一般用 Collection，不用直接调用它。
func (h *Host) StorageGet(ctx context.Context, p StorageGetParams) (*StorageEntry, error) {
	var out StorageGetResult
	err := h.storage(ctx, MethodStorageGet, &p.StorageRef, &p, &out)
	return out.Entry, err
}

// StorageList 列出数据。
func (h *Host) StorageList(ctx context.Context, p StorageListParams) (StorageListResult, error) {
	var out StorageListResult
	err := h.storage(ctx, MethodStorageList, &p.StorageRef, &p, &out)
	return out, err
}

// StorageWrite 一次写入几条数据，要么全部写入，要么都不写。
func (h *Host) StorageWrite(ctx context.Context, p StorageWriteParams) error {
	return h.storage(ctx, MethodStorageWrite, &p.StorageRef, &p, nil)
}

// Collection 是一组同样格式的数据。
//
//	var shows = plugin.Collection[Show]{Name: "shows", Scope: plugin.PerUser}
//
// 在工具、命令和钩子里要把收到的 ctx 传进来，归属由它决定。
type Collection[T any] struct {
	Name  string
	Scope string
}

// Entry 是一条数据和它的键。
type Entry[T any] struct {
	Key   string
	Value T
	// Owner 只在 All 的结果里有。
	Owner Owner
}

func (c Collection[T]) get(ctx context.Context, h *Host, owner *Owner, key string) (v T, rev int64, err error) {
	e, err := h.StorageGet(ctx, StorageGetParams{StorageRef{Scope: c.Scope, Owner: owner}, c.Name, key})
	if err != nil || e == nil {
		return v, 0, err
	}
	return v, e.Rev, json.Unmarshal(e.Value, &v)
}

func (c Collection[T]) write(ctx context.Context, h *Host, owner *Owner, key string, v *T, rev *int64) error {
	w := StorageWrite{Collection: c.Name, Key: key, Rev: rev}
	if v != nil {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		w.Value = raw
	}
	return h.StorageWrite(ctx, StorageWriteParams{StorageRef{Scope: c.Scope, Owner: owner}, []StorageWrite{w}})
}

// Get 读取一条，没有时 found 为 false。
func (c Collection[T]) Get(ctx context.Context, h *Host, key string) (v T, found bool, err error) {
	v, rev, err := c.get(ctx, h, nil, key)
	return v, rev != 0, err
}

// Put 写入一条，已有的直接换掉。要根据原来的内容改时用 Update。
func (c Collection[T]) Put(ctx context.Context, h *Host, key string, v T) error {
	return c.write(ctx, h, nil, key, &v, nil)
}

// Delete 删除一条，没有时不算错误。
func (c Collection[T]) Delete(ctx context.Context, h *Host, key string) error {
	return c.write(ctx, h, nil, key, nil, nil)
}

// Update 读出一条，用 change 改过再写回，没有时从零值开始。
//
// 期间被别处改过时会重新读取并再次执行 change，因此 change 不能有其他副作用。change 返回错误时不写。
func (c Collection[T]) Update(ctx context.Context, h *Host, key string, change func(v *T) error) error {
	for range 10 {
		v, rev, err := c.get(ctx, h, nil, key)
		if err != nil {
			return err
		}
		if err := change(&v); err != nil {
			return err
		}
		if err := c.write(ctx, h, nil, key, &v, &rev); !errors.Is(err, ErrConflict) {
			return err
		}
	}
	return ErrConflict
}

// List 列出键以 prefix 开头的数据，next 不为空时还有下一页，作为 after 传回来。
func (c Collection[T]) List(ctx context.Context, h *Host, prefix, after string) (list []Entry[T], next string, err error) {
	return c.list(ctx, h, StorageListParams{StorageRef: StorageRef{Scope: c.Scope}, Collection: c.Name, Prefix: prefix, After: after})
}

// All 列出所有归属的数据，用于后台任务和更新数据格式。Scope 是 PerUser 时需要 users.read 权限。
func (c Collection[T]) All(ctx context.Context, h *Host, after string) (list []Entry[T], next string, err error) {
	return c.list(ctx, h, StorageListParams{StorageRef: StorageRef{Scope: c.Scope}, Collection: c.Name, After: after, All: true})
}

func (c Collection[T]) list(ctx context.Context, h *Host, p StorageListParams) ([]Entry[T], string, error) {
	out, err := h.StorageList(ctx, p)
	if err != nil {
		return nil, "", err
	}
	list := make([]Entry[T], len(out.Entries))
	for i, e := range out.Entries {
		list[i].Key = e.Key
		if e.Owner != nil {
			list[i].Owner = *e.Owner
		}
		if err := json.Unmarshal(e.Value, &list[i].Value); err != nil {
			return nil, "", fmt.Errorf("读取 %s: %w", e.Key, err)
		}
	}
	return list, out.Next, nil
}

// PutFor 写入指定归属的数据，只能在 Plugin.Migrate 里使用。
func (c Collection[T]) PutFor(ctx context.Context, h *Host, owner Owner, key string, v T) error {
	return c.write(ctx, h, &owner, key, &v, nil)
}

// DeleteFor 删除指定归属的数据，只能在 Plugin.Migrate 里使用。
func (c Collection[T]) DeleteFor(ctx context.Context, h *Host, owner Owner, key string) error {
	return c.write(ctx, h, &owner, key, nil, nil)
}
