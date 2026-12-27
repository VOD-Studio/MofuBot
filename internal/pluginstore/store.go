// Package pluginstore 替插件保存数据，每个插件一个 SQLite 文件，可以各自留底、换回和删除。
package pluginstore

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // 纯 Go 驱动，镜像无需 CGO

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const (
	maxValue  = 1 << 20
	maxWrites = 100
	maxList   = 500
	// maxReply 限制一页的大小，超过时提前分页。
	maxReply = 8 << 20
	// maxUser 是一个人在一个插件里能存多少，maxPages 是一个插件一共能存多少（每页 4 KB，合 512 MB）。
	maxUser  = 8 << 20
	maxPages = 128 << 10
	// keepSnapshots 是更新数据格式之前留的底最多保留几份。
	keepSnapshots = 3
)

// ErrInvalid 表示插件给的参数不对。
var ErrInvalid = errors.New("读写数据的参数不对")

// ErrFull 表示存满了。
var ErrFull = errors.New("插件的数据存满了")

var collectionPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)

const schema = `CREATE TABLE IF NOT EXISTS entries (
	scope TEXT NOT NULL, site TEXT NOT NULL, owner TEXT NOT NULL, collection TEXT NOT NULL, key TEXT NOT NULL,
	value BLOB NOT NULL, rev INTEGER NOT NULL,
	PRIMARY KEY (scope, site, owner, collection, key)
)`

// Store 保存全部插件的数据，每个插件一个文件夹。
type Store struct {
	dir  string
	mu   sync.Mutex
	open map[string]*sql.DB
}

// New 创建 Store，文件都放在 dir 里。
func New(dir string) *Store { return &Store{dir: dir, open: map[string]*sql.DB{}} }

func (s *Store) file(id string) string { return filepath.Join(s.dir, id, "data.db") }

func (s *Store) snapshots(id string) string { return filepath.Join(s.dir, id, "snapshots") }

// Exists 判断插件存过数据没有。
func (s *Store) Exists(id string) bool {
	_, err := os.Stat(s.file(id))
	return err == nil
}

func (s *Store) db(ctx context.Context, id string) (*sql.DB, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if db := s.open[id]; db != nil {
		return db, nil
	}
	if err := os.MkdirAll(filepath.Join(s.dir, id), 0o700); err != nil {
		return nil, err
	}
	q := url.Values{"_txlock": {"immediate"}, "_pragma": {"journal_mode(WAL)", "busy_timeout(5000)", "synchronous(NORMAL)", "max_page_count(" + strconv.Itoa(maxPages) + ")"}}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: s.file(id)}).EscapedPath()+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return nil, errors.Join(fmt.Errorf("打开插件 %s 的数据: %w", id, err), db.Close())
	}
	s.open[id] = db
	return db, nil
}

// release 关闭一个插件的数据库，之后可以换掉文件。
// 调用方持有 mu，换完文件再放开，免得还没结束的请求又打开原来的文件。
func (s *Store) release(id string) error {
	db := s.open[id]
	delete(s.open, id)
	if db == nil {
		return nil
	}
	return db.Close()
}

// Close 关闭全部数据库。
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out error
	for id, db := range s.open {
		out = errors.Join(out, db.Close())
		delete(s.open, id)
	}
	return out
}

// Remove 删除一个插件的全部数据和留底。
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return errors.Join(s.release(id), os.RemoveAll(filepath.Join(s.dir, id)))
}

// Version 是数据格式的版本，还没有存过数据时为 0。
func (s *Store) Version(ctx context.Context, id string) (v int, err error) {
	if !s.Exists(id) {
		return 0, nil
	}
	db, err := s.db(ctx, id)
	if err == nil {
		err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	}
	return v, err
}

// SetVersion 记下数据格式的版本。
func (s *Store) SetVersion(ctx context.Context, id string, v int) error {
	db, err := s.db(ctx, id)
	if err == nil {
		_, err = db.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(v))
	}
	return err
}

// Snapshot 给现在的数据留一份底，返回它的文件名。最旧的会被清掉。
func (s *Store) Snapshot(ctx context.Context, id string) (string, error) {
	version, err := s.Version(ctx, id)
	if err != nil {
		return "", err
	}
	db, err := s.db(ctx, id)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(s.snapshots(id), 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%d-%d.db", time.Now().UnixMicro(), version)
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", filepath.Join(s.snapshots(id), name)); err != nil {
		return "", fmt.Errorf("给插件 %s 的数据留底: %w", id, err)
	}
	list, err := s.list(id)
	if err != nil {
		return "", err
	}
	for _, old := range list[min(len(list), keepSnapshots):] {
		err = errors.Join(err, os.Remove(filepath.Join(s.snapshots(id), old.name)))
	}
	return name, err
}

// Copy 把每个插件现在的数据完整复制到 dir 里，文件夹结构与原来相同，不含留底。
func (s *Store) Copy(ctx context.Context, dir string) error {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !s.Exists(e.Name()) {
			continue
		}
		db, err := s.db(ctx, e.Name())
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(dir, e.Name()), 0o700); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, "VACUUM INTO ?", filepath.Join(dir, e.Name(), "data.db")); err != nil {
			return fmt.Errorf("复制插件 %s 的数据: %w", e.Name(), err)
		}
	}
	return nil
}

type snapshot struct {
	name    string
	at      int64
	version int
}

// list 从新到旧列出留底。
func (s *Store) list(id string) ([]snapshot, error) {
	entries, err := os.ReadDir(s.snapshots(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []snapshot
	for _, e := range entries {
		at, version, ok := strings.Cut(strings.TrimSuffix(e.Name(), ".db"), "-")
		a, err1 := strconv.ParseInt(at, 10, 64)
		v, err2 := strconv.Atoi(version)
		if ok && err1 == nil && err2 == nil {
			out = append(out, snapshot{e.Name(), a, v})
		}
	}
	slices.SortFunc(out, func(a, b snapshot) int { return cmp.Compare(b.at, a.at) })
	return out, nil
}

// Readable 返回版本不高于 version 的最新一份留底，没有时为空。
func (s *Store) Readable(id string, version int) (string, error) {
	list, err := s.list(id)
	if i := slices.IndexFunc(list, func(v snapshot) bool { return v.version <= version }); i >= 0 {
		return list[i].name, err
	}
	return "", err
}

// Facts 说明插件存了多少。
type Facts struct {
	Records int `json:"records"`
	// People 是有个人数据的人数，Rooms 是有数据的聊天室数。
	People int `json:"people"`
	Rooms  int `json:"rooms"`
}

const countFacts = `SELECT count(*), count(DISTINCT CASE WHEN scope = 'user' THEN site || char(10) || owner END), count(DISTINCT CASE WHEN scope = 'room' THEN site || char(10) || owner END) FROM `

// Facts 数一数插件存的数据，没有存过时都是 0。
func (s *Store) Facts(ctx context.Context, id string) (f Facts, err error) {
	if !s.Exists(id) {
		return f, nil
	}
	db, err := s.db(ctx, id)
	if err != nil {
		return f, err
	}
	err = db.QueryRowContext(ctx, countFacts+`entries`).Scan(&f.Records, &f.People, &f.Rooms)
	return f, err
}

// Behind 找到版本不高于 version 的最新一份留底，返回它的时间（毫秒）和之后多出来的记录数。没有留底时时间为 0。
func (s *Store) Behind(ctx context.Context, id string, version int) (at int64, added int, err error) {
	name, err := s.Readable(id, version)
	if err != nil || name == "" {
		return 0, 0, err
	}
	list, err := s.list(id)
	if err != nil {
		return 0, 0, err
	}
	if i := slices.IndexFunc(list, func(v snapshot) bool { return v.name == name }); i >= 0 {
		at = time.UnixMicro(list[i].at).UnixMilli()
	}
	now, err := s.Facts(ctx, id)
	if err != nil {
		return 0, 0, err
	}
	old, err := sql.Open("sqlite", "file:"+(&url.URL{Path: filepath.Join(s.snapshots(id), name)}).EscapedPath()+"?mode=ro")
	if err != nil {
		return 0, 0, err
	}
	var then int
	err = errors.Join(old.QueryRowContext(ctx, `SELECT count(*) FROM entries`).Scan(&then), old.Close())
	return at, max(0, now.Records-then), err
}

// Record 是导出的一条数据。
type Record struct {
	Scope      string          `json:"scope"`
	Site       string          `json:"site,omitempty"`
	Owner      string          `json:"owner,omitempty"`
	Collection string          `json:"collection"`
	Key        string          `json:"key"`
	Value      json.RawMessage `json:"value"`
}

// Export 依次给出插件存的全部数据。
func (s *Store) Export(ctx context.Context, id string, each func(Record) error) error {
	if !s.Exists(id) {
		return nil
	}
	db, err := s.db(ctx, id)
	if err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, `SELECT scope, site, owner, collection, key, value FROM entries ORDER BY scope, site, owner, collection, key`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var r Record
		var value []byte
		if err := rows.Scan(&r.Scope, &r.Site, &r.Owner, &r.Collection, &r.Key, &value); err != nil {
			return err
		}
		r.Value = value
		if err := each(r); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Undo 换回刚留的底，然后删掉它。
func (s *Store) Undo(id, name string) error {
	if err := s.Restore(id, name); err != nil {
		return err
	}
	return os.Remove(filepath.Join(s.snapshots(id), name))
}

// Restore 用一份留底换掉现在的数据。插件必须已经停下。
func (s *Store) Restore(id, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.release(id); err != nil {
		return err
	}
	raw, err := os.Open(filepath.Join(s.snapshots(id), name)) // #nosec G304 -- 文件名由 list 给出
	if err != nil {
		return err
	}
	defer func() { _ = raw.Close() }()
	fresh, err := os.OpenFile(s.file(id)+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) // #nosec G304
	if err != nil {
		return err
	}
	_, err = io.Copy(fresh, raw)
	if err = errors.Join(err, fresh.Sync(), fresh.Close()); err != nil {
		return err
	}
	// 旧的日志不能留给换上来的文件，先复制好再删，中途失败时原来的数据还在。
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(s.file(id) + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.Rename(s.file(id)+".new", s.file(id))
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w：%s", ErrInvalid, fmt.Sprintf(format, args...))
}

func check(collection, key string) error {
	if !collectionPattern.MatchString(collection) {
		return invalid("集合的名称 %q 要用小写字母开头，由小写字母、数字、下划线和连字符组成", collection)
	}
	if key == "" || len(key) > 512 {
		return invalid("键不能为空，也不能超过 512 字节")
	}
	return nil
}

// Get 读取一条数据，没有时返回 nil。
func (s *Store) Get(ctx context.Context, id, scope string, o plugin.Owner, collection, key string) (*plugin.StorageEntry, error) {
	if err := check(collection, key); err != nil {
		return nil, err
	}
	db, err := s.db(ctx, id)
	if err != nil {
		return nil, err
	}
	e := plugin.StorageEntry{Key: key}
	var value []byte
	err = db.QueryRowContext(ctx, `SELECT value, rev FROM entries WHERE scope = ? AND site = ? AND owner = ? AND collection = ? AND key = ?`, scope, o.SiteID, o.ID, collection, key).Scan(&value, &e.Rev)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	e.Value = value
	return &e, err
}

// List 列出一个归属的数据，o 为空时列出所有归属的。
func (s *Store) List(ctx context.Context, id string, o *plugin.Owner, p plugin.StorageListParams) (out plugin.StorageListResult, err error) {
	out.Entries = []plugin.StorageEntry{}
	if err := check(p.Collection, "-"); err != nil {
		return out, err
	}
	limit := min(max(p.Limit, 0), maxList)
	if limit == 0 {
		limit = 100
	}
	var after [3]string // 网站、归属、键
	if p.After != "" && json.Unmarshal([]byte(p.After), &after) != nil {
		return out, invalid("after 要用上一页给的 next")
	}
	db, err := s.db(ctx, id)
	if err != nil {
		return out, err
	}
	query := `SELECT site, owner, key, value, rev FROM entries WHERE scope = ? AND collection = ? AND substr(key, 1, ?) = ? AND (site, owner, key) > (?, ?, ?)`
	args := []any{p.Scope, p.Collection, len([]rune(p.Prefix)), p.Prefix, after[0], after[1], after[2]}
	if o != nil {
		query += ` AND site = ? AND owner = ?`
		args = append(args, o.SiteID, o.ID)
	}
	rows, err := db.QueryContext(ctx, query+` ORDER BY site, owner, key LIMIT ?`, append(args, limit+1)...)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	size := 0
	for rows.Next() {
		var (
			e     plugin.StorageEntry
			owner plugin.Owner
			value []byte
		)
		if err := rows.Scan(&owner.SiteID, &owner.ID, &e.Key, &value, &e.Rev); err != nil {
			return out, err
		}
		if size += len(value); len(out.Entries) == limit || len(out.Entries) > 0 && size > maxReply {
			next, err := json.Marshal(after)
			out.Next = string(next)
			return out, err
		}
		if e.Value = value; o == nil {
			e.Owner = &owner
		}
		out.Entries, after = append(out.Entries, e), [3]string{owner.SiteID, owner.ID, e.Key}
	}
	return out, rows.Err()
}

// Write 写入一个归属的几条数据，其中一条写不了时全部不写。
func (s *Store) Write(ctx context.Context, id, scope string, o plugin.Owner, writes []plugin.StorageWrite) error {
	if len(writes) == 0 || len(writes) > maxWrites {
		return invalid("一次要写 1-%d 条", maxWrites)
	}
	for _, w := range writes {
		if err := check(w.Collection, w.Key); err != nil {
			return err
		}
		if len(w.Value) > maxValue {
			return invalid("%s 太大了，一条最多 1 MB", w.Key)
		}
	}
	db, err := s.db(ctx, id)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	grows := false
	for _, w := range writes {
		var rev int64
		err := tx.QueryRowContext(ctx, `SELECT rev FROM entries WHERE scope = ? AND site = ? AND owner = ? AND collection = ? AND key = ?`, scope, o.SiteID, o.ID, w.Collection, w.Key).Scan(&rev)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if w.Rev != nil && *w.Rev != rev {
			return plugin.ErrConflict
		}
		if len(w.Value) == 0 {
			_, err = tx.ExecContext(ctx, `DELETE FROM entries WHERE scope = ? AND site = ? AND owner = ? AND collection = ? AND key = ?`, scope, o.SiteID, o.ID, w.Collection, w.Key)
		} else {
			grows = true
			// 用时间作版本，删掉又重新写入的也不会与原来的相同。
			_, err = tx.ExecContext(ctx, `INSERT INTO entries (scope, site, owner, collection, key, value, rev) VALUES (?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT DO UPDATE SET value = excluded.value, rev = excluded.rev`, scope, o.SiteID, o.ID, w.Collection, w.Key, []byte(w.Value), max(rev+1, time.Now().UnixMicro()))
		}
		if err != nil {
			return full(err)
		}
	}
	if scope == plugin.PerUser && grows {
		var size int
		if err := tx.QueryRowContext(ctx, `SELECT SUM(length(value)) FROM entries WHERE scope = ? AND site = ? AND owner = ?`, scope, o.SiteID, o.ID).Scan(&size); err != nil {
			return err
		}
		if size > maxUser {
			return fmt.Errorf("%w：每个人最多 8 MB", ErrFull)
		}
	}
	return full(tx.Commit())
}

func full(err error) error {
	if err != nil && strings.Contains(err.Error(), "database or disk is full") {
		return ErrFull
	}
	return err
}
