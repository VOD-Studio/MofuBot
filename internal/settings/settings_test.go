package settings

import (
	"errors"
	"strings"
	"testing"
)

func TestThemeRejectsWhatVisitorsShouldNotGet(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Theme){
		"颜色带着别的内容": func(v *Theme) { v.Dark.Surface = "#fff;}*{display:none" },
		"圆角太大":     func(v *Theme) { v.Radius = 400 },
		"没有的字体":    func(v *Theme) { v.Font = "url(x)" },
		"外部图片":     func(v *Theme) { v.Style = `.a{background:url(https://example.com/a.png)}` },
		"内部变量":     func(v *Theme) { v.Style = `:host{--mb-text:red}` },
		"样式太长":     func(v *Theme) { v.Style = strings.Repeat("a", maxStyle+1) },
	} {
		v := Default()
		change(&v.Widget.Theme)
		if err := v.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s：%v", name, err)
		}
	}
}
