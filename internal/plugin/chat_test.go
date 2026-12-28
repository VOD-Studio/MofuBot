package plugin

import (
	"errors"
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/rpc"
	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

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
