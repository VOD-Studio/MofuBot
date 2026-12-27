package config

import "testing"

func TestPublicURL(t *testing.T) {
	load := func(url string) (string, error) {
		env := map[string]string{"MOFUBOT_PUBLIC_URL": url, "MOFUBOT_ADMIN_TOKEN": "test-admin-token-0123456789", "MOFUBOT_DATA_DIR": t.TempDir()}
		c, err := Load(func(k string) string { return env[k] })
		if err != nil {
			return "", err
		}
		return c.PublicURL, nil
	}
	for in, want := range map[string]string{"": "", "https://mofu.example/": "https://mofu.example", "http://10.0.0.2:8787/bot/": "http://10.0.0.2:8787/bot"} {
		if got, err := load(in); err != nil || got != want {
			t.Errorf("%q：%q %v", in, got, err)
		}
	}
	for _, bad := range []string{"mofu.example", "ftp://mofu.example", "https://mofu.example/?a=1", "https://mofu.example/#x"} {
		if _, err := load(bad); err == nil {
			t.Errorf("%q 应报错", bad)
		}
	}
}
