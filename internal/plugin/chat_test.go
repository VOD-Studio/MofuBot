package plugin

import (
	"errors"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	outlets "github.com/VOD-Studio/mofubot/internal/platform"
	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func TestChatChangesRespectRoomScope(t *testing.T) {
	m := &Manager{Rooms: &outlets.Service{}}
	i := &instance{manifest: &plugin.Manifest{ID: "guard"}}
	i.settings.Audience = assistant.Audience{Access: assistant.AccessAll, Sites: []string{"site"}, Rooms: []string{"site/platform:bot:-1"}}
	for _, method := range []string{plugin.MethodHostChatEdit, plugin.MethodHostChatDelete} {
		_, err := m.handleChat(t.Context(), i, method, []byte(`{"room":{"site_id":"site","room_id":"platform:bot:-2"},"message_id":"3","message_ids":["3"],"text":"改过"}`))
		if e, ok := errors.AsType[*rpc.Error](err); !ok || e.Code != plugin.CodeRefused {
			t.Errorf("%s 不能修改同一渠道其他群里的消息：%v", method, err)
		}
	}
}

func TestSeeRefusesBadImages(t *testing.T) {
	small := "data:image/png;base64,AAAA"
	for name, images := range map[string][]string{
		"网址不会去取": {"https://example.com/a.png"},
		"太大":     {"data:image/png;base64," + strings.Repeat("A", maxLookSize*4/3+200)},
		"太多":     strings.Split(strings.Repeat(small+" ", maxLook)+small, " "),
	} {
		_, err := (&Manager{}).see(t.Context(), plugin.HostGenerateParams{Images: images})
		if e, ok := errors.AsType[*rpc.Error](err); !ok || e.Code != rpc.CodeInvalidParams {
			t.Errorf("%s：应拒绝，实际 %v", name, err)
		}
	}
}
