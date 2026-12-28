package assistant

import (
	"strings"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/persona"
)

func TestParticipationAndReplyRespectPersona(t *testing.T) {
	p := persona.Persona{
		Name: "小叶", Interests: "特别喜欢老地图", Reactions: "被纠正时收起玩笑", Boundaries: "不猜别人的住址",
		Group: "聊城市沿革才插话", Private: "独处时聊旅行", Examples: "正例：从哪一版地图开始看？",
		Perspective: "总在找消失的地名", Humor: "给地标安个临时职务", Familiarity: "对方回来说走过才问路况",
		Participation: persona.Participation{
			Eager: "旧街道", Selective: "能纠正一个标注时", Listen: "晒机票", Avoid: "猜住址",
		},
	}
	listen, reply := ParticipationPrompt(p), PersonaPrompt(p)
	for _, want := range []string{p.Interests, p.Perspective, p.Reactions, p.Familiarity, p.Boundaries} {
		if !strings.Contains(listen, want) || !strings.Contains(reply, want) {
			t.Errorf("判断和发言都需要知道：%s", want)
		}
	}
	v := p.Participation
	for _, want := range []string{v.Eager, v.Selective, v.Listen, v.Avoid} {
		if !strings.Contains(listen, want) || strings.Contains(reply, want) {
			t.Errorf("没人叫时才按话题挑选，不能把 %q 当成私聊或办事限制", want)
		}
	}
	if !strings.Contains(listen, p.Group) || strings.Contains(listen, p.Private) || strings.Contains(listen, p.Examples) || strings.Contains(listen, p.Humor) {
		t.Fatalf("群聊判断不应看到私聊规则或整套示例：%s", listen)
	}
	if !strings.Contains(reply, p.Examples) || !strings.Contains(reply, p.Humor) || strings.Contains(reply, p.Group) || strings.Contains(reply, p.Private) {
		t.Fatalf("正式发言应带示例，但场合由本次对话选择：%s", reply)
	}
}
