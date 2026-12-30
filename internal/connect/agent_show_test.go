package connect

import (
	"strings"
	"testing"
)

func TestChange(t *testing.T) {
	for _, tt := range []struct {
		name, before, after, diff string
		added, removed            int
	}{
		{"改一行", "a\nb\nc\n", "a\nx\nc\n", " a\n-b\n+x\n c", 1, 1},
		{"新文件", "", "a\nb\n", "+a\n+b", 2, 0},
		{"删光", "a\n", "", "-a", 0, 1},
	} {
		got := change("a.go", tt.before, tt.after)
		if got.Diff != tt.diff || got.Added != tt.added || got.Removed != tt.removed {
			t.Errorf("%s：%+v", tt.name, got)
		}
	}
	var long strings.Builder
	for range 5000 {
		long.WriteString("一行\n")
	}
	if got := change("a.go", long.String(), "别的\n"); got.Added != 1 || got.Removed != 5000 || len(got.Diff) > 64<<10 {
		t.Errorf("很长的文件也要算对行数，差异有上限：+%d -%d %d", got.Added, got.Removed, len(got.Diff))
	}
}

func TestTail(t *testing.T) {
	if text, omitted := tail("一\n二\n"); text != "一\n二" || omitted != 0 {
		t.Errorf("短的原样保留：%q %d", text, omitted)
	}
	long := strings.Repeat("0123456789\n", 5000) + "最后"
	text, omitted := tail(long)
	if !strings.HasSuffix(text, "最后") || omitted == 0 || strings.Count(text, "\n")+1+omitted != 5001 {
		t.Errorf("应留末尾并说明省略的行数：%d 行，省略 %d", strings.Count(text, "\n")+1, omitted)
	}
}
