package plugin

import (
	"testing"
	"time"
)

func TestParseCronAndNext(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name  string
		expr  string
		loc   *time.Location
		after time.Time
		want  time.Time
	}{
		{
			name:  "每15分钟",
			expr:  "*/15 * * * *",
			loc:   time.UTC,
			after: time.Date(2026, 6, 1, 10, 15, 0, 0, time.UTC),
			want:  time.Date(2026, 6, 1, 10, 30, 0, 0, time.UTC),
		},
		{
			name:  "工作日早9点跨周末",
			expr:  "0 9 * * 1-5",
			loc:   shanghai,
			after: time.Date(2026, 6, 5, 9, 0, 0, 0, shanghai), // 周五 09:00
			want:  time.Date(2026, 6, 8, 9, 0, 0, 0, shanghai), // 周一 09:00
		},
		{
			name:  "周日支持7和0",
			expr:  "30 20 * * 7",
			loc:   shanghai,
			after: time.Date(2026, 6, 6, 12, 0, 0, 0, shanghai), // 周六
			want:  time.Date(2026, 6, 7, 20, 30, 0, 0, shanghai),
		},
		{
			name:  "闰年2月29日",
			expr:  "0 0 29 2 *",
			loc:   time.UTC,
			after: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
			want:  time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC),
		},
		{
			name:  "夏令时跳过不存在的02:30",
			expr:  "30 2 * * *",
			loc:   la,
			after: time.Date(2026, 3, 8, 1, 0, 0, 0, la), // 2026-03-08 02:00 跳到 03:00
			want:  time.Date(2026, 3, 9, 2, 30, 0, 0, la),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec, err := parseCron(tc.expr)
			if err != nil {
				t.Fatalf("parseCron(%q) failed: %v", tc.expr, err)
			}
			got, err := spec.Next(tc.after, tc.loc)
			if err != nil {
				t.Fatalf("Next failed: %v", err)
			}
			if !got.Equal(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}

	for _, bad := range []string{"", "* * *", "60 * * * *", "0 24 * * *", "0 0 32 * *", "0 0 * 13 *", "0 0 * * 8", "*/0 * * * *", "5-2 * * * *"} {
		if _, err := parseCron(bad); err == nil {
			t.Errorf("parseCron(%q) 应当拒绝", bad)
		}
	}
}
