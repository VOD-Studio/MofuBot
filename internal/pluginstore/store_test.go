package pluginstore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func put(key, value string) plugin.StorageWrite {
	raw, _ := json.Marshal(value)
	return plugin.StorageWrite{Collection: "c", Key: key, Value: raw}
}

func TestWrite(t *testing.T) {
	s := New(t.TempDir())
	defer func() { _ = s.Close() }()
	alice, bob := plugin.Owner{SiteID: "s", ID: "a"}, plugin.Owner{SiteID: "s", ID: "b"}
	write := func(o plugin.Owner, list ...plugin.StorageWrite) error {
		return s.Write(t.Context(), "p", plugin.PerUser, o, list)
	}
	get := func(o plugin.Owner, key string) *plugin.StorageEntry {
		t.Helper()
		e, err := s.Get(t.Context(), "p", plugin.PerUser, o, "c", key)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	if err := write(alice, put("k", "一")); err != nil {
		t.Fatal(err)
	}
	if get(bob, "k") != nil || string(get(alice, "k").Value) != `"一"` {
		t.Error("不同的人不能看到对方的数据")
	}

	first := get(alice, "k").Rev
	changed, zero := put("k", "二"), int64(0)
	changed.Rev = &first
	if err := write(alice, changed); err != nil {
		t.Fatal(err)
	}
	if err := write(alice, put("other", "x"), changed); !errors.Is(err, plugin.ErrConflict) || get(alice, "other") != nil {
		t.Errorf("被改过时应全部不写：%v", err)
	}
	if err := write(alice, plugin.StorageWrite{Collection: "c", Key: "k"}, plugin.StorageWrite{Collection: "c", Key: "none"}); err != nil || get(alice, "k") != nil {
		t.Errorf("没有删掉：%v", err)
	}
	again := put("k", "三")
	again.Rev = &zero
	if err := write(alice, again); err != nil || get(alice, "k").Rev <= first {
		t.Errorf("删掉后重新写的版本应更大：%v", err)
	}

	big := strings.Repeat("a", maxValue-2)
	for i := range 7 {
		if err := write(bob, put(string(rune('a'+i)), big)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(write(bob, put("h", big)), write(alice, put("a", big))); err != nil {
		t.Fatal(err)
	}
	if err := write(bob, put("i", "再多一点")); !errors.Is(err, ErrFull) || get(bob, "i") != nil {
		t.Errorf("每个人有上限：%v", err)
	}
	if err := write(bob, plugin.StorageWrite{Collection: "c", Key: "a"}); err != nil {
		t.Errorf("存满了也要能删：%v", err)
	}
	for _, w := range []plugin.StorageWrite{put("", "x"), {Collection: "C!", Key: "k"}, put("k", big+"aa")} {
		if err := write(alice, w); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s 不应写入：%v", w.Key, err)
		}
	}
	page, err := s.List(t.Context(), "p", &bob, plugin.StorageListParams{StorageRef: plugin.StorageRef{Scope: plugin.PerUser}, Collection: "c"})
	if err != nil || len(page.Entries) != 7 {
		t.Errorf("%d %v", len(page.Entries), err)
	}
}

func TestList(t *testing.T) {
	s := New(t.TempDir())
	defer func() { _ = s.Close() }()
	for _, who := range []string{"a", "b"} {
		list := make([]plugin.StorageWrite, 0, 4)
		for _, key := range []string{"番/3", "番/1", "番/2", "书/1"} {
			list = append(list, put(key, who+key))
		}
		if err := s.Write(t.Context(), "p", plugin.PerUser, plugin.Owner{SiteID: "s", ID: who}, list); err != nil {
			t.Fatal(err)
		}
	}
	collect := func(o *plugin.Owner, prefix string) string {
		var got []string
		p := plugin.StorageListParams{StorageRef: plugin.StorageRef{Scope: plugin.PerUser}, Collection: "c", Prefix: prefix, Limit: 2}
		for {
			out, err := s.List(t.Context(), "p", o, p)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range out.Entries {
				got = append(got, strings.Trim(string(e.Value), `"`))
				if (e.Owner == nil) != (o != nil) {
					t.Error("只有列出所有人的时才说明是谁的")
				}
			}
			if p.After = out.Next; p.After == "" {
				return strings.Join(got, " ")
			}
		}
	}
	if got := collect(&plugin.Owner{SiteID: "s", ID: "b"}, "番/"); got != "b番/1 b番/2 b番/3" {
		t.Error(got)
	}
	if got := collect(nil, "番/"); got != "a番/1 a番/2 a番/3 b番/1 b番/2 b番/3" {
		t.Error(got)
	}
	if _, err := s.List(t.Context(), "p", nil, plugin.StorageListParams{Collection: "c", After: "乱写"}); !errors.Is(err, ErrInvalid) {
		t.Error(err)
	}
}

func TestSnapshots(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	defer func() { _ = s.Close() }()
	write := func(value string) {
		t.Helper()
		if err := s.Write(t.Context(), "p", plugin.PerPlugin, plugin.Owner{}, []plugin.StorageWrite{put("k", value)}); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(value string, version int) {
		t.Helper()
		e, err := s.Get(t.Context(), "p", plugin.PerPlugin, plugin.Owner{}, "c", "k")
		if v, err2 := s.Version(t.Context(), "p"); errors.Join(err, err2) != nil || string(e.Value) != `"`+value+`"` || v != version {
			t.Errorf("应为 %s 版本 %d：%+v %d", value, version, e, v)
		}
	}
	if v, err := s.Version(t.Context(), "p"); v != 0 || err != nil || s.Exists("p") {
		t.Error("只看版本不应建出文件")
	}
	for v := range 5 {
		write(string(rune('0' + v)))
		if err := s.SetVersion(t.Context(), "p", v); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Snapshot(t.Context(), "p"); err != nil {
			t.Fatal(err)
		}
	}
	if files, _ := os.ReadDir(filepath.Join(dir, "p", "snapshots")); len(files) != keepSnapshots {
		t.Errorf("只留最近几份：%v", files)
	}
	if name, _ := s.Readable("p", 1); name != "" {
		t.Errorf("更新的留底旧版也读不了：%s", name)
	}
	write("后来")
	name, _ := s.Readable("p", 3)
	for range 2 {
		if err := s.Restore("p", name); err != nil {
			t.Fatal(err)
		}
		expect("3", 3)
		write("又改了")
	}
	name, _ = s.Snapshot(t.Context(), "p")
	write("坏了")
	if err := s.Undo("p", name); err != nil {
		t.Fatal(err)
	}
	expect("又改了", 3)
	if err := s.Remove("p"); err != nil || s.Exists("p") {
		t.Error("卸载后应全部删除", err)
	}
}

func TestServePerPersona(t *testing.T) {
	s := New(t.TempDir())
	defer func() { _ = s.Close() }()
	calls := map[string]plugin.Scope{
		"c1": {SiteID: "s1", PersonaID: "p1", Persona: "小莫"},
		"c2": {SiteID: "s1", PersonaID: "p1", Persona: "改名后的小莫"},
		"c3": {SiteID: "s1", PersonaID: "p2", Persona: "另一个角色"},
		"c4": {SiteID: "s1"},
	}
	access := Access{Find: func(call string) (plugin.Scope, bool) { v, ok := calls[call]; return v, ok }}
	write := func(call, val string) error {
		raw, _ := json.Marshal(plugin.StorageWriteParams{
			StorageRef: plugin.StorageRef{Call: call, Scope: plugin.PerPersona},
			Writes:     []plugin.StorageWrite{put("day", val)},
		})
		_, err := s.Serve(t.Context(), "rhythm", access, plugin.MethodStorageWrite, raw)
		return err
	}
	get := func(call string) (*plugin.StorageEntry, error) {
		raw, _ := json.Marshal(plugin.StorageGetParams{
			StorageRef: plugin.StorageRef{Call: call, Scope: plugin.PerPersona},
			Collection: "c", Key: "day",
		})
		out, err := s.Serve(t.Context(), "rhythm", access, plugin.MethodStorageGet, raw)
		if err != nil {
			return nil, err
		}
		return out.(plugin.StorageGetResult).Entry, nil
	}
	if err := write("c1", "整理照片"); err != nil {
		t.Fatal(err)
	}
	// 同一个 PersonaID 即使改名也能读到同一份数据；另一个人设读不到。
	if e, err := get("c2"); err != nil || e == nil || string(e.Value) != `"整理照片"` {
		t.Fatalf("同一人设改名后应读到原数据：%+v %v", e, err)
	}
	if e, err := get("c3"); err != nil || e != nil {
		t.Fatalf("不同人设不应串数据：%+v %v", e, err)
	}
	if err := write("c4", "无ID"); err == nil {
		t.Fatal("缺少 PersonaID 时应拒绝写入 PerPersona")
	}
}
