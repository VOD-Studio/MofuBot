package logs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// maxFile 是一个日志文件的大小，超过后换一个，只留最近两个。
const maxFile = 1 << 20

// load 接上次留下的日志。由调用方持有 mu。
func (l *Buffer) load() {
	if l.File == "" || l.opened {
		return
	}
	l.opened = true
	var saved []string
	for _, name := range []string{l.File + ".1", l.File} {
		raw, _ := os.ReadFile(name) // #nosec G304 -- 路径由程序决定。读不到时只是看不到以前的
		saved = append(saved, strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")...)
	}
	for _, line := range saved {
		if line != "" {
			l.lines = append(l.lines, line)
		}
	}
	l.lines = l.lines[max(len(l.lines)-l.Limit, 0):]
}

// save 把新的几行写进文件。写不进去时仍能在内存里看到，不影响插件运行。由调用方持有 mu。
func (l *Buffer) save(lines []string) {
	if l.File == "" || len(lines) == 0 || os.MkdirAll(filepath.Dir(l.File), 0o700) != nil {
		return
	}
	if info, err := os.Stat(l.File); err == nil && info.Size() > maxFile {
		_ = os.Rename(l.File, l.File+".1")
	}
	f, err := os.OpenFile(l.File, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.WriteString(strings.Join(lines, "\n") + "\n")
	_ = f.Close()
}

// Remove 删除保存的日志。
func (l *Buffer) Remove() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.File == "" {
		return nil
	}
	var errs []error
	for _, name := range []string{l.File, l.File + ".1"} {
		if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
