package plugin

import (
	"slices"
	"testing"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

// 延长的调用带着原来的因果链和服务链，只有自己能收回，同时最多 maxHeld 件，插件停下后全部收回。
func TestHold(t *testing.T) {
	m := &Manager{calls: map[string]activeCall{}, held: map[string]func(){}}
	who, end := m.beginExtended("a", plugin.Scope{SiteID: "s", Speaker: "user:1"}, "mood", callMeta{causationID: "evt", eventDepth: 2, eventChain: []string{"b"}, serviceChain: []string{"c"}})
	if _, err := m.hold("b", who.Call); err == nil {
		t.Error("别的插件不能延长")
	}
	out, err := m.hold("a", who.Call)
	if err != nil {
		t.Fatal(err)
	}
	end()
	call := out.(plugin.CallParams).Call
	got := m.calls[call]
	if got.scope.Speaker != "user:1" || got.moodKey != "mood" || got.causationID != "evt" || got.eventDepth != 2 || !slices.Equal(got.eventChain, []string{"b"}) || !slices.Equal(got.serviceChain, []string{"c"}) {
		t.Errorf("%+v", got)
	}
	if _, err := m.hold("a", who.Call); err == nil {
		t.Error("已经结束的不能延长")
	}
	m.release("b", call)
	if len(m.calls) != 1 {
		t.Error("别的插件不能收回")
	}
	for range maxHeld - 1 {
		if _, err := m.hold("a", call); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.hold("a", call); err == nil || len(m.calls) != maxHeld {
		t.Error("太多了要拒绝，也不能留下没人收的", err, len(m.calls))
	}
	m.release("a", call)
	m.releaseAll("a")
	if len(m.calls) != 0 || len(m.held) != 0 {
		t.Error(m.calls, len(m.held))
	}
}
