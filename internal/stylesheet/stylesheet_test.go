package stylesheet

import (
	"strings"
	"testing"
)

func TestCheckAllowsOrdinaryStyles(t *testing.T) {
	for _, css := range []string{
		"",
		`[part~="bubble"]{border-radius:4px;color:oklch(63% .2 25)}`,
		`.a{background:url(/images/bg.png)}`,
		`.a{background:url("../bg.png") , url( 'x/y.webp' )}`,
		`.a{background:url(data:image/png;base64,AAAA)}`,
		`.a{background:image-set("a.png" 1x, "b.png" 2x)}`,
		`.a{filter:url(#blur)}`,
		`.a::before{content:"https://example.com"}`,
		`.a::before{content:"\201C"}`,
		`/* url(https://example.com) */.a{color:red}`,
		`.a{color:var(--mb-text);--mofubot-bg:#fff}`,
		`.a{width:calc(1px * var(--x))}`,
		`:host([data-theme="dark"]) & {color:red}`,
	} {
		if err := Check(css, "--mb-", "--config-"); err != nil {
			t.Errorf("%s: %v", css, err)
		}
	}
}

func TestCheckRejectsOtherSites(t *testing.T) {
	for _, css := range []string{
		`.a{background:url(https://example.com/a.png)}`,
		`.a{background:URL("HTTPS://example.com/a.png")}`,
		`.a{background:url(//example.com/a.png)}`,
		`.a{background:url(/\\example.com/a.png)}`,
		`.a{background:url(/\/example.com/a.png)}`,
		`.a{background:url("\\\\example.com/a.png")}`,
		`.a{background:url("h\
ttps://example.com")}`,
		"\n.a{background:url(\"ht\ttps://example.com\")}",
		`.a{background:\75rl(https://example.com)}`,
		`.a{background:u\72 l("https://example.com")}`,
		`.a{background:url(\68ttps://example.com)}`,
		`.a{background:image-set("https://example.com/a.png" 1x)}`,
		`.a{background:-webkit-image-set(url(https://example.com/a.png) 1x)}`,
		`.a{--x:"https://example.com";background:image-set(var(--x) 1x)}`,
		`.a{--x:url(https://example.com)}`,
		`.a{background:src("https://example.com")}`,
		`.a{background:src(var(--x))}`,
		`.a{background:url(data:text/html,x)}`,
		`.a{background:url(blob:https://example.com/1)}`,
		`.a{background:url(https://example.com`,
		`@import "a.css";`,
		`@im\70ort url(a.css);`,
		`.a{--mb-text:red}`,
		`.a{--mb-text/**/ :red}`,
		`.a{-\2d config-bg:red}`,
		".a{content:'\x00'}",
		"\xff",
	} {
		if err := Check(css, "--mb-", "--config-"); err == nil {
			t.Errorf("没有拦下：%s", css)
		}
	}
}

func TestCheckShortensLongAddresses(t *testing.T) {
	err := Check(`.a{background:url(https://example.com/` + strings.Repeat("长", 200) + `)}`)
	if err == nil || len([]rune(err.Error())) > 130 {
		t.Fatal(err)
	}
}

func FuzzCheck(f *testing.F) {
	f.Add(`.a{background:u\72 l("https://example.com")}`)
	f.Add(`"\`)
	f.Add(`url(\`)
	f.Fuzz(func(_ *testing.T, css string) { _ = Check(css, "--mb-") })
}
