package main

import "testing"

func TestUpdaterEnvSet(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"主服务只配了更新器凭据", map[string]string{"MOFUBOT_UPDATER_TOKEN": "0123456789abcdef"}, false},
		{"主服务配了更新器地址与凭据", map[string]string{"MOFUBOT_UPDATER_URL": "http://mofubot-updater:8791", "MOFUBOT_UPDATER_TOKEN": "0123456789abcdef"}, false},
		{"更新器指定了目标容器", map[string]string{"MOFUBOT_UPDATER_TOKEN": "0123456789abcdef", "MOFUBOT_UPDATER_CONTAINER": "mofubot"}, true},
		{"更新器指定了监听地址", map[string]string{"MOFUBOT_UPDATER_ADDR": ":8791"}, true},
		{"空白值不算", map[string]string{"MOFUBOT_UPDATER_HEALTH_URL": "  "}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := updaterEnvSet(func(k string) string { return c.env[k] }); got != c.want {
				t.Fatalf("updaterEnvSet = %v, want %v", got, c.want)
			}
		})
	}
}
