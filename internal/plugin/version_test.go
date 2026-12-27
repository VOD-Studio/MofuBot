package plugin

import "testing"

func TestNewer(t *testing.T) {
	// 从旧到新。
	order := []string{"0.9", "1.0.0-alpha", "1.0.0-beta.2", "1.0.0-beta.10", "1.0.0-beta.x", "1.0.0-rc.1", "1.0.0", "1.2.9", "1.2.10", "2"}
	for i, a := range order {
		for j, b := range order {
			if newer(a, b) != (i > j) {
				t.Errorf("newer(%s, %s) = %v", a, b, i <= j)
			}
		}
	}
	for _, v := range [][2]string{{"1.0", "1.0.0"}, {"1.0.0+2", "1.0.0+1"}, {"dev", "1.0"}, {"2.0", "dev"}, {"", "1.0"}} {
		if newer(v[0], v[1]) {
			t.Errorf("%s 不应比 %s 新", v[0], v[1])
		}
	}
}
