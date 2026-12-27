package plugin

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// cronSpec 是标准 5 段 crontab（分 时 日 月 周）的位图表示。
type cronSpec struct {
	minute uint64
	hour   uint32
	dom    uint32
	month  uint16
	dow    uint8
	domAny bool
	dowAny bool
}

func parseCron(expr string) (cronSpec, error) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return cronSpec{}, errors.New("cron 表达式必须包含 5 段（分 时 日 月 周）")
	}
	minute, _, err := parseCronField(fields[0], 0, 59, false)
	if err != nil {
		return cronSpec{}, fmt.Errorf("分钟段无效: %w", err)
	}
	hour, _, err := parseCronField(fields[1], 0, 23, false)
	if err != nil {
		return cronSpec{}, fmt.Errorf("小时段无效: %w", err)
	}
	dom, domAny, err := parseCronField(fields[2], 1, 31, false)
	if err != nil {
		return cronSpec{}, fmt.Errorf("日期段无效: %w", err)
	}
	month, _, err := parseCronField(fields[3], 1, 12, false)
	if err != nil {
		return cronSpec{}, fmt.Errorf("月份段无效: %w", err)
	}
	dow, dowAny, err := parseCronField(fields[4], 0, 6, true)
	if err != nil {
		return cronSpec{}, fmt.Errorf("星期段无效: %w", err)
	}
	return cronSpec{
		minute: minute,
		hour:   uint32(hour),
		dom:    uint32(dom),
		month:  uint16(month),
		dow:    uint8(dow),
		domAny: domAny,
		dowAny: dowAny,
	}, nil
}

func parseCronField(raw string, minVal, maxVal int, allowSevenAsZero bool) (mask uint64, anyWildcard bool, err error) {
	if raw == "*" {
		for v := minVal; v <= maxVal; v++ {
			mask |= 1 << uint(v)
		}
		return mask, true, nil
	}
	for _, part := range strings.Split(raw, ",") {
		if part == "" {
			return 0, false, errors.New("包含空项")
		}
		base, stepStr, hasStep := strings.Cut(part, "/")
		step := 1
		if hasStep {
			n, err := strconv.Atoi(stepStr)
			if err != nil || n <= 0 || n > maxVal-minVal+1 {
				return 0, false, fmt.Errorf("步长 %q 无效", stepStr)
			}
			step = n
		}
		var start, end int
		switch {
		case base == "*":
			start, end = minVal, maxVal
		case strings.Contains(base, "-"):
			a, b, _ := strings.Cut(base, "-")
			var err1, err2 error
			start, err1 = parseCronNum(a, minVal, maxVal, allowSevenAsZero)
			end, err2 = parseCronNum(b, minVal, maxVal, allowSevenAsZero)
			if err1 != nil || err2 != nil {
				return 0, false, fmt.Errorf("范围 %q 无效", base)
			}
			// 星期段允许 5-7（周五到周日）写成 5..0 的循环区间，但其他段必须 start <= end。
			if allowSevenAsZero && b == "7" && end == 0 {
				for v := start; v <= 6; v += step {
					mask |= 1 << uint(v)
				}
				if (7-start)%step == 0 {
					mask |= 1 << 0
				}
				continue
			}
			if start > end {
				return 0, false, fmt.Errorf("范围 %q 起点大于终点", base)
			}
		default:
			v, err := parseCronNum(base, minVal, maxVal, allowSevenAsZero)
			if err != nil {
				return 0, false, err
			}
			start = v
			if hasStep {
				end = maxVal
			} else {
				end = v
			}
		}
		for v := start; v <= end; v += step {
			mask |= 1 << uint(v)
		}
	}
	if mask == 0 {
		return 0, false, errors.New("没有匹配的值")
	}
	return mask, false, nil
}

func parseCronNum(s string, minVal, maxVal int, allowSevenAsZero bool) (int, error) {
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("数值 %q 无效", s)
	}
	if allowSevenAsZero && v == 7 {
		return 0, nil
	}
	if v < minVal || v > maxVal {
		return 0, fmt.Errorf("数值 %d 超出范围 [%d,%d]", v, minVal, maxVal)
	}
	return v, nil
}

// Next 返回严格晚于 after 的下一次匹配时刻（按 loc 计算日历与夏令时）。
func (c cronSpec) Next(after time.Time, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}
	t := after.In(loc).Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(5, 0, 0)
	for !t.After(limit) {
		if c.month&(1<<uint(t.Month())) == 0 {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, loc)
			continue
		}
		if !c.matchDay(t) {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc)
			continue
		}
		if c.hour&(1<<uint(t.Hour())) == 0 {
			// 按小时步进，避免夏令时切换日陷入无限循环。
			next := t.Add(time.Hour)
			t = time.Date(next.Year(), next.Month(), next.Day(), next.Hour(), 0, 0, 0, loc)
			continue
		}
		if c.minute&(1<<uint(t.Minute())) == 0 {
			t = t.Add(time.Minute)
			continue
		}
		return t, nil
	}
	return time.Time{}, errors.New("五年内没有满足条件的触发时间")
}

func (c cronSpec) matchDay(t time.Time) bool {
	domOK := c.dom&(1<<uint(t.Day())) != 0
	dowOK := c.dow&(1<<uint(t.Weekday())) != 0
	if c.domAny && c.dowAny {
		return true
	}
	if c.domAny {
		return dowOK
	}
	if c.dowAny {
		return domOK
	}
	// 标准 crontab 语义：日期与星期同时限定时，满足其一即可。
	return domOK || dowOK
}
