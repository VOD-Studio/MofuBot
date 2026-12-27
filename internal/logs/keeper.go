package logs

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// keepDays 是日志保留的天数，包括今天。
	keepDays = 7
	// maxDay 是一天的日志大小，反复出错时不会写满磁盘。
	maxDay = 16 << 20
	suffix = ".jsonl"
)

// Entry 是一条日志。
type Entry struct {
	At time.Time `json:"at"`
	// Level 是 info、warn 或 error。
	Level string `json:"level"`
	// Source 是写下它的部分，对应 internal 里的包名。
	Source string `json:"source"`
	Text   string `json:"text"`
	// About 是有关的对象，例如 site、plugin、model。
	About map[string]string `json:"about,omitempty"`
}

// String 是下载和标准错误输出里的一行。
func (e Entry) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s %s", e.At.Local().Format("2006/01/02 15:04:05"), strings.ToUpper(e.Level), e.Text)
	keys := make([]string, 0, len(e.About))
	for k := range e.About {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, " %s=%q", k, e.About[k])
	}
	return b.String()
}

// Keeper 把日志按天保存在目录里，同时写到 Echo。它是 slog 的处理程序，可并发使用。
type Keeper struct {
	Dir  string
	Echo io.Writer

	mu   sync.Mutex
	day  string
	file *os.File
	size int64
}

var _ slog.Handler = (*Keeper)(nil)

// Enabled 实现 slog.Handler。
func (k *Keeper) Enabled(_ context.Context, level slog.Level) bool { return level >= slog.LevelInfo }

// WithAttrs 实现 slog.Handler。
func (k *Keeper) WithAttrs(attrs []slog.Attr) slog.Handler { return &scoped{keeper: k, attrs: attrs} }

// WithGroup 实现 slog.Handler。分组对查看日志没有帮助，内容仍然保留。
func (k *Keeper) WithGroup(string) slog.Handler { return k }

// scoped 是带有固定内容的 Keeper。
type scoped struct {
	keeper *Keeper
	attrs  []slog.Attr
}

func (s *scoped) Enabled(ctx context.Context, level slog.Level) bool {
	return s.keeper.Enabled(ctx, level)
}
func (s *scoped) WithGroup(string) slog.Handler { return s }
func (s *scoped) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &scoped{keeper: s.keeper, attrs: append(slices.Clip(s.attrs), attrs...)}
}
func (s *scoped) Handle(ctx context.Context, r slog.Record) error {
	r = r.Clone()
	r.AddAttrs(s.attrs...)
	return s.keeper.Handle(ctx, r)
}

// Handle 实现 slog.Handler。
func (k *Keeper) Handle(_ context.Context, r slog.Record) error {
	e := Entry{At: r.Time, Level: "info", Source: source(r.PC), Text: clip(r.Message)}
	if e.At.IsZero() {
		e.At = time.Now()
	}
	switch {
	case r.Level >= slog.LevelError:
		e.Level = "error"
	case r.Level >= slog.LevelWarn:
		e.Level = "warn"
	}
	r.Attrs(func(a slog.Attr) bool {
		if v := a.Value.Resolve().String(); v != "" {
			if e.About == nil {
				e.About = map[string]string{}
			}
			e.About[a.Key] = clip(v)
		}
		return true
	})
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.Echo != nil {
		_, _ = fmt.Fprintln(k.Echo, e)
	}
	return k.write(e.At, append(raw, '\n'))
}

// write 写入当天的文件，换日时删除过期的。调用时已经加锁。
func (k *Keeper) write(at time.Time, line []byte) error {
	if k.Dir == "" {
		return nil
	}
	if day := at.Local().Format(time.DateOnly); day != k.day {
		if k.file != nil {
			_ = k.file.Close()
			k.file = nil
		}
		if err := os.MkdirAll(k.Dir, 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(filepath.Join(k.Dir, day+suffix), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		info, err := f.Stat()
		if err != nil {
			return errors.Join(err, f.Close())
		}
		k.day, k.file, k.size = day, f, info.Size()
		k.clean(at)
	}
	if k.size+int64(len(line)) > maxDay {
		return nil
	}
	n, err := k.file.Write(line)
	k.size += int64(n)
	return err
}

func (k *Keeper) clean(now time.Time) {
	names, _ := k.days()
	oldest := now.Local().AddDate(0, 0, 1-keepDays).Format(time.DateOnly) + suffix
	for _, name := range names {
		if name < oldest {
			_ = os.Remove(filepath.Join(k.Dir, name))
		}
	}
}

// days 返回有日志的文件，从旧到新。
func (k *Keeper) days() (names []string, err error) {
	list, err := os.ReadDir(k.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	for _, e := range list {
		if _, bad := time.Parse(time.DateOnly, strings.TrimSuffix(e.Name(), suffix)); bad == nil && strings.HasSuffix(e.Name(), suffix) {
			names = append(names, e.Name())
		}
	}
	return names, err
}

// Each 从旧到新读出保留的日志。
func (k *Keeper) Each(visit func(Entry) error) error {
	names, err := k.days()
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := k.read(name, visit); err != nil {
			return err
		}
	}
	return nil
}

func (k *Keeper) read(name string, visit func(Entry) error) error {
	f, err := os.Open(filepath.Join(k.Dir, name)) // #nosec G304 -- 文件名来自日志目录，并且是日期
	if errors.Is(err, fs.ErrNotExist) {
		return nil // 刚好过期
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	in := bufio.NewReader(f)
	for {
		line, err := in.ReadBytes('\n')
		var e Entry
		// 异常退出时最后一行可能不完整。
		if json.Unmarshal(bytes.TrimSpace(line), &e) == nil {
			if err := visit(e); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// Filter 是查看日志的条件，留空表示不限制。
type Filter struct {
	// Level 是最低的级别：warn 包括出错的。
	Level string
	// Text 不区分大小写，匹配内容和有关的对象。
	Text string
	// Key 与 Value 只看和一个对象有关的。
	Key, Value string
}

func (f Filter) match(e Entry) bool {
	if f.Level == "error" && e.Level != "error" || f.Level == "warn" && e.Level == "info" {
		return false
	}
	if f.Key != "" && e.About[f.Key] != f.Value {
		return false
	}
	if f.Text == "" {
		return true
	}
	want := strings.ToLower(f.Text)
	if strings.Contains(strings.ToLower(e.Text), want) {
		return true
	}
	for _, v := range e.About {
		if strings.Contains(strings.ToLower(v), want) {
			return true
		}
	}
	return false
}

// Recent 返回最近 limit 条符合条件的日志，从新到旧。
func (k *Keeper) Recent(f Filter, limit int) ([]Entry, error) {
	names, err := k.days()
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for _, name := range slices.Backward(names) {
		var day []Entry
		if err := k.read(name, func(e Entry) error {
			if f.match(e) {
				day = append(day, e)
				// 只留最近的，避免一天的日志全部放进内存。
				if len(day) >= 2*limit {
					day = append(day[:0], day[len(day)-limit:]...)
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
		slices.Reverse(day)
		out = append(out, day...)
		if len(out) >= limit {
			return out[:limit], nil
		}
	}
	return out, nil
}

// source 从写日志的位置得知是哪个部分。
func source(pc uintptr) string {
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	_, name, ok := strings.Cut(frame.Function, "/internal/")
	if !ok {
		return ""
	}
	name, _, _ = strings.Cut(name, ".")
	name, _, _ = strings.Cut(name, "/")
	return name
}

func clip(s string) string {
	s = strings.TrimRight(s, "\n")
	if len(s) > maxLine {
		return strings.ToValidUTF8(s[:maxLine], "") + "…"
	}
	return s
}
