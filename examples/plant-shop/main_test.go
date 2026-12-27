package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/VOD-Studio/mofubot/examples/plant-shop/shop"
)

func TestLoginCookie(t *testing.T) {
	for _, tc := range []struct {
		shopURL, requestURL string
		secure              bool
	}{
		{"http://127.0.0.1:8790", "http://127.0.0.1:8790", false},
		{"http://localhost", "https://localhost", true},
		{"https://shop.example", "http://127.0.0.1:8790", true},
		{"http://shop.example", "http://shop.example", true},
	} {
		handler := routes(shop.New(tc.shopURL), nil, "")
		for _, path := range []string{"/login?as=alice", "/logout"} {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.requestURL+path, nil))
			cookies := w.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatalf("%s%s 返回的 Cookie：%v", tc.requestURL, path, cookies)
			}
			c := cookies[0]
			if c.Name != "demo_user" || c.Path != "/" || !c.HttpOnly || c.Secure != tc.secure || c.SameSite != http.SameSiteStrictMode {
				t.Errorf("%s 经 %s%s 的登录保护不符：%s", tc.shopURL, tc.requestURL, path, c)
			}
			if path == "/logout" && c.MaxAge >= 0 || path != "/logout" && c.Value != "alice" {
				t.Errorf("%s 未正确设置或清除身份：%s", path, c)
			}
		}
	}
}
