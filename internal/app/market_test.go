package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/internal/plugin"
)

func TestPluginMarket(t *testing.T) {
	h := newHarness(t)
	manifest := func(id, version string) string {
		return `{"id":"` + id + `","name":"` + id + `","version":"` + version + `","protocol":1,"command":["./run"]}`
	}
	h.app.Plugins.Bundle, h.app.Plugins.MarketAge = t.TempDir(), 0
	for name, body := range map[string]string{"plugin.json": manifest("dice", "1"), "run": "#!/bin/sh"} {
		if err := os.MkdirAll(filepath.Join(h.app.Plugins.Bundle, "dice"), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(h.app.Plugins.Bundle, "dice", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(files[r.URL.Path]) }))
	defer server.Close()
	publish := func(id, version, sum string) string {
		archive := pack(t, map[string][]byte{"plugin.json": []byte(manifest(id, version)), "run": []byte("#!/bin/sh")})
		files["/p/"+id+".zip"] = archive
		if sum == "" {
			v := sha256.Sum256(archive)
			sum = hex.EncodeToString(v[:])
		}
		return `{"id":"` + id + `","name":"` + id + `","version":"` + version + `","download":"` + id + `.zip","sha256":"` + sum + `","homepage":"javascript:alert(1)"}`
	}
	index := func(list ...string) { files["/p/index.json"] = []byte(`{"plugins":[` + strings.Join(list, ",") + `]}`) }
	index(publish("weather", "1.0", ""), publish("broken", "1.0", strings.Repeat("0", 64)), `{"id":"nosum","name":"没有校验和","version":"1","download":"a.zip"}`)
	source := server.URL + "/p/index.json"

	put := func(list ...string) (int, plugin.Market) {
		body, _ := json.Marshal(map[string][]string{"sources": list})
		var out plugin.Market
		return h.admin("PUT", "market/sources", body, &out), out
	}
	if code, _ := put("http://example.com/index.json"); code != 400 {
		t.Errorf("不应接受没有加密的目录：%d", code)
	}
	code, market := put(source, server.URL+"/missing")
	if code != 200 || len(market.Plugins) != 3 || market.Plugins[0].Source != plugin.Bundled || market.Plugins[1].Homepage != "" || market.Sources[0].Error != "" || market.Sources[1].Error == "" {
		t.Fatalf("应列出自带的和目录里完整的插件：%d %+v", code, market)
	}
	install := func(source, id string) int {
		body, _ := json.Marshal(map[string]string{"source": source, "id": id})
		return h.admin("POST", "market/install", body, nil)
	}
	for _, v := range []struct {
		source, id string
		code       int
	}{{plugin.Bundled, "dice", 200}, {source, "weather", 200}, {source, "broken", 400}, {source, "nosum", 400}, {plugin.Bundled, "../dice", 400}} {
		if code := install(v.source, v.id); code != v.code {
			t.Errorf("安装 %s：%d", v.id, code)
		}
	}
	if v, err := h.app.Plugins.Get("weather"); err != nil || v.Settings.Enabled {
		t.Errorf("安装后应默认停用：%+v %v", v, err)
	}
	if _, err := h.app.Plugins.Get("broken"); err == nil {
		t.Error("校验和不符时不应安装")
	}
	index(publish("weather", "1.1", ""))
	if h.admin("GET", "market", nil, &market); market.Plugins[0].Installed != "1" || market.Plugins[1].Installed != "1.0" || market.Plugins[1].Version != "1.1" {
		t.Errorf("应看出可以更新：%+v", market.Plugins)
	}

	bundle := func(id, version string) {
		if err := os.MkdirAll(filepath.Join(h.app.Plugins.Bundle, id), 0o750); err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{"plugin.json": manifest(id, version), "run": "#!/bin/sh"} {
			if err := os.WriteFile(filepath.Join(h.app.Plugins.Bundle, id, name), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	// 自带的插件随新版本升级，没装过的不会装上，更旧的不会换回去。
	bundle("dice", "1.0.1")
	bundle("weather", "0.9")
	bundle("extra", "1")
	h.app.Plugins.UpgradeBundled(t.Context())
	for id, want := range map[string]string{"dice": "1.0.1", "weather": "1.0"} {
		if v, err := h.app.Plugins.Get(id); err != nil || v.Manifest.Version != want {
			t.Errorf("%s 应为 %s：%+v %v", id, want, v.Manifest, err)
		}
	}
	if _, err := h.app.Plugins.Get("extra"); err == nil {
		t.Error("没装过的自带插件不应自动安装")
	}

	t.Run("换了来源就不再沿用配置", func(t *testing.T) {
		secretive := func(name string) []byte {
			return []byte(`{"id":"weather","name":"` + name + `","version":"1.0","protocol":1,"command":["./run"],"config":[{"key":"key","label":"密钥","type":"secret"}]}`)
		}
		upload := func(name string) (v plugin.View) {
			if code := h.admin("POST", "plugins", pack(t, map[string][]byte{"plugin.json": secretive(name), "run": []byte("#!/bin/sh")}), &v); code != 200 {
				t.Fatal(code)
			}
			return v
		}
		if v := upload("甲"); v.Source != plugin.Uploaded {
			t.Fatalf("应记下来源：%+v", v)
		}
		if code := h.admin("PUT", "plugins/weather", []byte(`{"enabled":true,"access":"all","config":{"key":"钥"}}`), nil); code != 200 {
			t.Fatal(code)
		}
		if v := upload("甲"); len(v.Secrets) != 1 || !v.Settings.Enabled {
			t.Fatalf("同一来源的升级应保留配置：%+v", v)
		}
		if h.admin("GET", "market", nil, &market); market.Plugins[len(market.Plugins)-1].InstalledFrom != plugin.Uploaded {
			t.Fatalf("应说明已安装的从哪里来：%+v", market.Plugins)
		}
		if code := install(source, "weather"); code != 200 {
			t.Fatal(code)
		}
		if v, _ := h.app.Plugins.Get("weather"); v.Source != source || v.Settings.Enabled {
			t.Fatalf("换了来源应先停用：%+v", v)
		}
		if v := upload("甲"); len(v.Secrets) != 0 {
			t.Fatalf("原来的密钥不能留给另一个来源：%+v", v)
		}
	})

	files["/p/weather.zip"] = files["/p/broken.zip"]
	sum := sha256.Sum256(files["/p/broken.zip"])
	files["/p/index.json"] = []byte(`{"plugins":[{"id":"weather","name":"天气","version":"2","download":"weather.zip","sha256":"` + hex.EncodeToString(sum[:]) + `"}]}`)
	if code := install(source, "weather"); code != 400 {
		t.Errorf("安装包里是另一个插件时不应安装：%d", code)
	}
}

// 目录里有很多版本时，可以挑一个装、换回旧版、自动更新。
func TestPluginVersions(t *testing.T) {
	h := newHarness(t)
	h.app.Plugins.MarketAge, h.app.Plugins.Version = 0, "0.2.16"
	files := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(files[r.URL.Path]) }))
	defer server.Close()
	release := func(version, inside, extra, config string) string {
		archive := pack(t, map[string][]byte{"plugin.json": []byte(`{"id":"weather","name":"Weather","version":"` + inside + `","protocol":1,"command":["./run"],"config":[` + config + `]}`), "run": []byte("#!/bin/sh\nexec cat")})
		files["/"+version+".zip"] = archive
		sum := sha256.Sum256(archive)
		return `{"version":"` + version + `","download":"` + version + `.zip","sha256":"` + hex.EncodeToString(sum[:]) + `"` + extra + `}`
	}
	publish := func(list ...string) {
		files["/index.json"] = []byte(`{"plugins":[{"id":"weather","name":"Weather","description":"Forecasts.","locales":{"zh":{"name":"天气","description":"天气预报"}},"versions":[` + strings.Join(list, ",") + `]}]}`)
	}
	list := make([]string, 0, 8) // 后面还要加一个版本
	list = append(list,
		release("1.0.0", "1.0.0", `,"date":"2026-10-28","notes":"First release.","notes_locales":{"zh":"第一个版本"}`, ""), release("1.10.0", "1.10.0", "", ""), release("1.9.0", "1.9.0", "", ""),
		release("1.11.0-beta.1", "1.11.0-beta.1", "", ""), release("2.0.0", "2.0.0", `,"min_mofubot":"0.3.0"`, ""), release("1.8.0", "1.7.9", "", ""), `{"version":"1.7.0","download":"none.zip"}`,
	)
	publish(list...)
	source := server.URL + "/index.json"
	body, _ := json.Marshal(map[string][]string{"sources": {source}})
	var market plugin.Market
	look := func() plugin.Offer {
		t.Helper()
		if code := h.admin("GET", "market", nil, &market); code != 200 || len(market.Plugins) != 1 {
			t.Fatalf("%d %+v", code, market)
		}
		return market.Plugins[0]
	}
	if code := h.admin("PUT", "market/sources", body, nil); code != 200 {
		t.Fatal(code)
	}
	offer, got := look(), []string{}
	for _, r := range offer.Versions {
		got = append(got, r.Version)
	}
	if want := "2.0.0 1.11.0-beta.1 1.10.0 1.9.0 1.8.0 1.0.0"; strings.Join(got, " ") != want {
		t.Errorf("版本应从新到旧，缺少校验和的不列出：%v", got)
	}
	if !offer.Versions[0].Blocked || !offer.Versions[1].Beta || offer.Version != "1.10.0" || offer.Versions[5].NotesLocales["zh"] != "第一个版本" {
		t.Errorf("应说明装不了的和测试版，默认装能用的正式版：%+v", offer)
	}

	install := func(version string) (int, plugin.View) {
		body, _ := json.Marshal(map[string]string{"source": source, "id": "weather", "version": version})
		var v plugin.View
		return h.admin("POST", "market/install", body, &v), v
	}
	for _, version := range []string{"2.0.0", "1.8.0", "3.0.0"} {
		if code, _ := install(version); code != 400 {
			t.Errorf("版本太新、与包里的不符或不存在时不应安装：%s %d", version, code)
		}
	}
	if code, v := install("1.9.0"); code != 200 || v.Manifest.Version != "1.9.0" || v.Settings.Enabled {
		t.Fatalf("应装上选中的版本：%d %+v", code, v)
	}
	save := func(s plugin.Settings) {
		t.Helper()
		s.Access = "all"
		body, _ := json.Marshal(s)
		if code := h.admin("PUT", "plugins/weather", body, nil); code != 200 {
			t.Fatal(code)
		}
	}
	update := func() string {
		t.Helper()
		if err := h.app.Plugins.AutoUpdate(t.Context()); err != nil {
			t.Fatal(err)
		}
		v, _ := h.app.Plugins.Get("weather")
		return v.Manifest.Version
	}
	if offer := look(); offer.Update != "1.10.0" || update() != "1.9.0" {
		t.Errorf("没有打开自动更新时只提示：%+v", offer)
	}
	save(plugin.Settings{AutoUpdate: true, Beta: true})
	if offer := look(); offer.Update != "1.11.0-beta.1" || update() != "1.11.0-beta.1" {
		t.Errorf("要测试版时更新到测试版：%+v", offer)
	}
	if offer := look(); offer.Update != "" {
		t.Errorf("装不了的版本不提示更新：%+v", offer)
	}
	if code, v := install("1.0.0"); code != 200 || v.Settings.AutoUpdate || !v.Settings.Beta || update() != "1.0.0" {
		t.Errorf("换回旧版后不应再自动升上去：%d %+v", code, v)
	}

	save(plugin.Settings{AutoUpdate: true})
	publish(append(list, release("1.12.0", "1.12.0", "", `{"key":"token","label":"Token","type":"secret","required":true}`))...)
	if got := update(); got != "1.0.0" {
		t.Errorf("新版要先填配置时不应自动换上：%s", got)
	}
}

func TestBundledPluginMigratesLosslesslyToOfficialCatalog(t *testing.T) {
	h := newHarness(t)
	probe := buildPlugin(t, "./testdata/probe")

	// 1. 准备自带插件目录（author: MofuBot，v1.0.0）。
	bundleDir := t.TempDir()
	bDir := filepath.Join(bundleDir, "cards")
	if err := os.MkdirAll(bDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bDir, "plugin"), probe, 0o700); err != nil {
		t.Fatal(err)
	}
	bManifest := `{"id":"cards","name":"Picture Cards","version":"1.0.0","author":"MofuBot","protocol":1,"command":["./plugin"],"config":[{"key":"theme","label":"Theme","type":"text"}]}`
	if err := os.WriteFile(filepath.Join(bDir, "plugin.json"), []byte(bManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	h.app.Plugins.Bundle = bundleDir

	// 安装自带插件并写入配置、启用。
	installBundled, _ := json.Marshal(map[string]string{"source": plugin.Bundled, "id": "cards"})
	if code := h.admin("POST", "market/install", installBundled, nil); code != 200 {
		t.Fatalf("安装自带插件失败：%d", code)
	}
	cfgBody, _ := json.Marshal(plugin.Settings{Enabled: true, Audience: assistant.Audience{Access: assistant.AccessAll}, Config: map[string]any{"theme": "pastel"}})
	if code := h.admin("PUT", "plugins/cards", cfgBody, nil); code != 200 {
		t.Fatalf("保存自带插件设置失败：%d", code)
	}

	// 2. 在模拟官方目录发布同 ID、同作者 MofuBot 的新版 1.1.0。
	v110 := pack(t, map[string][]byte{
		"plugin":      probe,
		"plugin.json": []byte(`{"id":"cards","name":"Picture Cards","version":"1.1.0","author":"MofuBot","protocol":1,"command":["./plugin"],"config":[{"key":"theme","label":"Theme","type":"text"}]}`),
	})
	sum := sha256.Sum256(v110)
	var catalogURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.json":
			_, _ = w.Write([]byte(`{"plugins":[{"id":"cards","name":"Picture Cards","author":"MofuBot","versions":[{"version":"1.1.0","download":"cards.zip","sha256":"` + hex.EncodeToString(sum[:]) + `"}]}]}`))
		case "/cards.zip":
			_, _ = w.Write(v110)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	catalogURL = srv.URL + "/index.json"
	h.app.Plugins.TrustedCatalogs = []string{catalogURL}

	srcBody, _ := json.Marshal(map[string][]string{"sources": {catalogURL}})
	if code := h.admin("PUT", "market/sources", srcBody, nil); code != 200 {
		t.Fatalf("保存目录源失败：%d", code)
	}

	// 市场应识别为官方更新，且 check 不报 Foreign。
	var market plugin.Market
	if code := h.admin("GET", "market", nil, &market); code != 200 {
		t.Fatal(code)
	}
	foundUpdate := false
	for _, o := range market.Plugins {
		if o.ID == "cards" && o.Source == catalogURL && o.Update == "1.1.0" {
			foundUpdate = true
		}
	}
	if !foundUpdate {
		t.Fatalf("自带官方插件应从官方目录识别到新版更新：%+v", market.Plugins)
	}

	checkBody, _ := json.Marshal(map[string]string{"source": catalogURL, "id": "cards", "version": "1.1.0"})
	var pkg plugin.Package
	if code := h.admin("POST", "market/check", checkBody, &pkg); code != 200 || pkg.Foreign {
		t.Fatalf("自带官方插件迁往官方目录不应判为异源：%d %+v", code, pkg)
	}

	// 从官方目录安装新版：配置、启用状态应完整保留，来源切到官方目录。
	var upgraded plugin.View
	if code := h.admin("POST", "market/install", checkBody, &upgraded); code != 200 {
		t.Fatalf("迁往官方目录安装失败：%d", code)
	}
	if upgraded.Manifest.Version != "1.1.0" || upgraded.Source != catalogURL || !upgraded.Settings.Enabled || upgraded.Settings.Config["theme"] != "pastel" {
		t.Fatalf("迁移后应保留启用状态与配置：%+v", upgraded)
	}
}
