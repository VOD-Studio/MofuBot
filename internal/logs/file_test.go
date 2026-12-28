package logs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 写进文件的日志下次启动还能看到，文件不会一直变大，删除后不留下东西。
func TestBufferFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "logs", "a.log")
	open := func() *Buffer { return &Buffer{Limit: 3, File: file} }
	b := open()
	b.Note("已启动")
	_, _ = b.Write([]byte("一\n二\n没有写完"))
	if got := strings.Join(open().Lines(), "|"); got != "[MofuBot] 已启动|一|二" {
		t.Errorf("%q", got)
	}
	b = open()
	b.Note("又启动了")
	if got := strings.Join(b.Lines(), "|"); got != "一|二|[MofuBot] 又启动了" {
		t.Errorf("%q", got)
	}
	line := strings.Repeat("x", 4000) + "\n"
	for range 700 {
		_, _ = b.Write([]byte(line))
	}
	list, err := os.ReadDir(filepath.Dir(file))
	if err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	for _, e := range list {
		if info, _ := e.Info(); info.Size() > maxFile+4096 {
			t.Errorf("%s 有 %d", e.Name(), info.Size())
		}
	}
	if err := b.Remove(); err != nil {
		t.Fatal(err)
	}
	if list, _ := os.ReadDir(filepath.Dir(file)); len(list) != 0 {
		t.Error(list)
	}
}
