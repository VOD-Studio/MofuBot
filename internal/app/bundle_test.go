package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/plugin"
	sdk "github.com/VOD-Studio/mofubot/sdk/plugin"
)

// 自带的插件都能启动，capabilities.json 与它们真正提供的一致，名称和说明有英文、中文和日文。
//
// 改了命令或工具之后，用 UPDATE=1 go test ./internal/app -run TestBundledPlugins 重新生成。
func TestBundledPlugins(t *testing.T) {
	dirs, err := filepath.Glob("../../plugins/*")
	if err != nil || len(dirs) == 0 {
		t.Fatal(dirs, err)
	}
	h := newHarness(t)
	for _, dir := range append(dirs, "../../examples/plugin-toolbox") {
		read := func(name string) []byte {
			raw, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil && os.Getenv("UPDATE") == "" {
				t.Fatal(err)
			}
			return raw
		}
		id := strings.TrimPrefix(filepath.Base(dir), "plugin-")
		t.Run(id, func(t *testing.T) {
			archive := pack(t, map[string][]byte{"plugin.json": read("plugin.json"), "plugin": buildPlugin(t, dir)})
			var v plugin.View
			if code := h.admin("POST", "plugins", archive, &v); code != 200 || v.Manifest.ID != id {
				t.Fatalf("%d %+v", code, v)
			}
			if code := h.admin("PUT", "plugins/"+id, []byte(`{"enabled":true,"access":"all","config":{"fresh":false}}`), nil); code != 200 {
				t.Fatal(code)
			}
			h.eventually(id+" 启动", func() bool { v, _ = h.app.Plugins.Get(id); return v.State == plugin.StateRunning })
			if os.Getenv("UPDATE") != "" {
				raw, _ := json.MarshalIndent(v.Capabilities, "", "\t")
				if err := os.WriteFile(filepath.Join(dir, "capabilities.json"), append(raw, '\n'), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var written sdk.Capabilities
			if err := json.Unmarshal(read("capabilities.json"), &written); err != nil {
				t.Fatal(err)
			}
			if a, b := plain(t, written), plain(t, v.Capabilities); !reflect.DeepEqual(a, b) {
				t.Errorf("capabilities.json 过时了，用 UPDATE=1 重新生成：\n%v\n%v", a, b)
			}
			for _, lang := range []string{"zh", "ja"} {
				if text := v.Manifest.Locales[lang]; text.Name == "" || text.Description == "" {
					t.Errorf("缺少 %s 的名称或说明", lang)
				}
				for _, f := range v.Manifest.Config {
					if text := f.Locales[lang]; text.Label == "" || (text.Help == "") != (f.Help == "") {
						t.Errorf("配置项 %s 缺少 %s 的写法", f.Key, lang)
					}
				}
				for _, c := range v.Capabilities.Commands {
					if c.Locales[lang] == "" {
						t.Errorf("命令 %s 缺少 %s 的说明", c.Name, lang)
					}
				}
				for _, tool := range v.Capabilities.Tools {
					if tool.Locales[lang] == "" {
						t.Errorf("工具 %s 缺少 %s 的标题", tool.Name, lang)
					}
				}
			}
			for _, p := range v.Manifest.Pages {
				var page sdk.Page
				if code := h.admin("GET", "plugins/"+id+"/pages/"+p.ID+"?lang=en", nil, &page); code != 200 || len(page.Sections) == 0 {
					t.Errorf("页面 %s：%d %+v", p.ID, code, page)
				}
			}
		})
	}
}

// plain 去掉 JSON 里空白的差别。
func plain(t *testing.T, v any) (out any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	if err != nil {
		t.Fatal(err)
	}
	return out
}
