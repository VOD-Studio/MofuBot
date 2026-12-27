package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
	"github.com/VOD-Studio/mofubot/sdk/plugin/plugintest"
	"github.com/VOD-Studio/mofubot/sdk/plugin/ui"
)

func admin(id, path string) plugin.UIRequest {
	return plugin.UIRequest{UI: id, Lang: "zh", Viewer: plugin.Viewer{Audience: "admin", Admin: true}, Route: plugin.Route{Path: path}, Context: map[string]string{"robot": "r1"}}
}

// kinds 数出界面里用到的组件，并找出 asset: 图片。
func kinds(t *testing.T, v any) (used, assets map[string]bool) {
	t.Helper()
	used, assets = map[string]bool{}, map[string]bool{}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		t.Fatal(err)
	}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, x := range v {
				walk(x)
			}
		case map[string]any:
			if kind, ok := v["type"].(string); ok {
				used[kind] = true
			}
			for _, x := range v {
				walk(x)
			}
		case string:
			if name, ok := strings.CutPrefix(v, "asset:"); ok {
				assets[name] = true
			}
		}
	}
	walk(tree)
	return used, assets
}

// 样例要用到每一种组件，三种语言都能打开，图片都在安装包里。
func TestGalleryShowsEveryComponent(t *testing.T) {
	s := plugintest.Start(t, build(), plugintest.Options{})
	used, assets := map[string]bool{}, map[string]bool{}
	add := func(v any) {
		u, a := kinds(t, v)
		for k := range u {
			used[k] = true
		}
		for k := range a {
			assets[k] = true
		}
	}
	for _, lang := range []string{"zh", "en", "ja"} {
		for _, at := range [][2]string{
			{"gallery", "/"}, {"gallery", "/layout"}, {"gallery", "/content"}, {"gallery", "/data"}, {"gallery", "/charts"},
			{"gallery", "/form"}, {"gallery", "/state"}, {"gallery", "/reader"}, {"feeds", "/"}, {"today", "/"}, {"note", "/"},
		} {
			r := admin(at[0], at[1])
			r.Lang = lang
			v, err := s.Open(t.Context(), r)
			if err != nil {
				t.Errorf("%s %s %s：%v", lang, at[0], at[1], err)
			}
			add(v)
		}
		if _, err := s.Act(t.Context(), func() plugin.UIRequest { r := admin("feeds", "/"); r.Action = "samples"; return r }()); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range ui.Kinds() {
		if !used[kind] {
			t.Errorf("没有用到 %s", kind)
		}
	}
	for name := range assets {
		if _, err := fs.Stat(os.DirFS("web"), name); err != nil {
			t.Error(err)
		}
	}
}

func TestFeeds(t *testing.T) {
	s := plugintest.Start(t, build(), plugintest.Options{})
	act := func(action string, args, form map[string]any) (ui.Reply, error) {
		r := admin("feeds", "/")
		r.Action, r.Args, r.Form = action, args, form
		return s.Act(t.Context(), r)
	}
	names := func(query map[string]string) string {
		r := admin("feeds", "/")
		r.Route.Query = query
		v, err := s.Open(t.Context(), r)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(v)
		return string(raw)
	}
	if got, err := act("add", nil, map[string]any{"url": "http://a.example/feed", "every": "day"}); err != nil || got.Errors["url"] == "" {
		t.Errorf("要说明哪里不对：%+v %v", got, err)
	}
	if _, err := act("add", nil, map[string]any{"url": "https://a.example/feed", "every": "day"}); err != nil {
		t.Fatal(err)
	}
	if got := names(nil); !strings.Contains(got, "a.example") {
		t.Error(got)
	}
	file := filepath.Join(t.TempDir(), "list.txt")
	if err := os.WriteFile(file, []byte("https://b.example/feed\n写错的\nhttps://c.example/feed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := admin("feeds", "/")
	r.Action, r.Form, r.Files = "import", map[string]any{"list": "file_1"}, []plugin.Upload{{ID: "file_1", Path: file}}
	if got, err := s.Act(t.Context(), r); err != nil || got.Toast == nil || !strings.Contains(got.Toast.Text, "2") {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := act("remove", map[string]any{"keys": []string{key("https://b.example/feed")}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := names(nil); strings.Contains(got, "b.example") || !strings.Contains(got, "c.example") {
		t.Error(got)
	}
}
