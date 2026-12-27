package plugin

import (
	"slices"
	"strconv"
	"strings"
)

// newer 判断版本 a 是否比 b 新。写成数字加点，测试版在后面加连字符，例如 1.2.0-beta.1 比 1.2.0 旧。
// 有一个不是这样写的就分不出新旧，返回 false。
func newer(a, b string) bool {
	x, before, ok := parseVersion(a)
	y, after, valid := parseVersion(b)
	if !ok || !valid {
		return false
	}
	for i := range max(len(x), len(y)) {
		var m, n int
		if i < len(x) {
			m = x[i]
		}
		if i < len(y) {
			n = y[i]
		}
		if m != n {
			return m > n
		}
	}
	if len(before) == 0 || len(after) == 0 {
		return len(before) == 0 && len(after) > 0
	}
	return slices.CompareFunc(before, after, comparePart) > 0
}

func parseVersion(text string) (numbers []int, beta []string, ok bool) {
	text, _, _ = strings.Cut(text, "+")
	core, rest, found := strings.Cut(text, "-")
	for part := range strings.SplitSeq(core, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, nil, false
		}
		numbers = append(numbers, n)
	}
	if found {
		beta = strings.Split(rest, ".")
	}
	return numbers, beta, true
}

// comparePart 比较测试版号的一段，数字按大小比，且排在文字前面。
func comparePart(a, b string) int {
	m, errA := strconv.Atoi(a)
	n, errB := strconv.Atoi(b)
	switch {
	case errA == nil && errB == nil:
		return m - n
	case errA == nil:
		return -1
	case errB == nil:
		return 1
	}
	return strings.Compare(a, b)
}
