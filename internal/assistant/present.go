package assistant

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/VOD-Studio/mofubot/protocol"
)

// 计划、反问和推荐只在能显示它们的聊天室里提供，内容随发言一起发出。
const (
	toolPlan      = "mofu_plan"
	toolAsk       = "mofu_ask"
	toolRecommend = "mofu_recommend"

	maxPlan    = 20
	maxChoices = 6
	maxPicks   = 8
	maxCompare = 8
	maxLabel   = 200
	maxReason  = 500
)

func (r *run) presentTools() []Tool {
	return []Tool{
		{
			Name: toolPlan, Title: "列计划", Quiet: true,
			Description: "要做三步以上的事时，先列出计划，对方会看到进度。每做完一步就再调用一次，给出全部步骤和最新的状态，结束前更新到最后的样子。简单的问答不要用。",
			Parameters:  schema(`{"type":"object","properties":{"steps":{"type":"array","minItems":2,"maxItems":20,"items":{"type":"object","properties":{"title":{"type":"string"},"status":{"type":"string","enum":["todo","doing","done"]}},"required":["title","status"]}}},"required":["steps"]}`),
			Run:         r.plan,
		},
		{
			Name: toolAsk, Title: "反问", Quiet: true,
			Description: "对方的要求有几种理解、又不能替他决定时，给出 2-6 个现成的答案让他点。先调用它，再在正文里只写要问的那句话。能自己判断的不要问。",
			Parameters:  schema(`{"type":"object","properties":{"choices":{"type":"array","minItems":2,"maxItems":6,"items":{"type":"object","properties":{"title":{"type":"string","description":"对方点了以后就当作他说的话"},"detail":{"type":"string","description":"一行补充"}},"required":["title"]}}},"required":["choices"]}`),
			Run:         r.ask,
		},
		{
			Name: toolRecommend, Title: "推荐", Quiet: true,
			Description: "推荐几样具体的东西（地方、歌、视频、网页、物品）时，用它做成可以一样样挑的卡片。先查到可靠的信息再推荐，网址只能用这次查到的。之后在正文里只写一句开场白。",
			Parameters:  schema(`{"type":"object","properties":{"items":{"type":"array","minItems":1,"maxItems":8,"items":{"type":"object","properties":{"kind":{"type":"string","enum":["place","song","video","page","thing"]},"title":{"type":"string"},"note":{"type":"string","description":"一行补充，例如时长、价格"},"reason":{"type":"string","description":"为什么适合对方"},"url":{"type":"string"},"values":{"type":"array","items":{"type":"string"},"description":"与 compare 一一对应"}},"required":["kind","title","reason"]}},"compare":{"type":"array","maxItems":8,"items":{"type":"string"},"description":"值得放在一起比的几项的名称，例如 人均、距离。同类的东西才需要"}},"required":["items"]}`),
			Run:         r.recommend,
		},
	}
}

func (r *run) plan(_ context.Context, args json.RawMessage) (string, error) {
	var in struct {
		Steps []protocol.PlanItem `json:"steps"`
	}
	if err := parse(args, &in); err != nil {
		return "", err
	}
	plan := make([]protocol.PlanItem, 0, len(in.Steps))
	for _, v := range in.Steps {
		if v.Title = clip(strings.TrimSpace(v.Title), maxLabel); v.Title != "" && len(plan) < maxPlan {
			v.Status = map[string]string{"doing": "running", "done": "ok"}[v.Status]
			plan = append(plan, v)
		}
	}
	if len(plan) == 0 {
		return "", toolError("计划不能是空的")
	}
	r.show(func(p *process) *protocol.Step {
		return p.put(protocol.Step{ID: toolPlan, Kind: protocol.StepTool, Title: "列计划", Icon: protocol.IconPlan, Status: "ok", Plan: plan})
	})
	return "对方看得到计划了，做完一步就更新一次", nil
}

func (r *run) ask(_ context.Context, args json.RawMessage) (string, error) {
	var in struct {
		Choices []protocol.Choice `json:"choices"`
	}
	if err := parse(args, &in); err != nil {
		return "", err
	}
	choices := make([]protocol.Choice, 0, maxChoices)
	for _, v := range in.Choices {
		v.Title, v.Detail = clip(strings.TrimSpace(v.Title), maxLabel), clip(strings.TrimSpace(v.Detail), maxLabel)
		same := func(c protocol.Choice) bool { return c.Title == v.Title }
		if v.Title != "" && len(choices) < maxChoices && !slices.ContainsFunc(choices, same) {
			choices = append(choices, v)
		}
	}
	if len(choices) < 2 {
		return "", toolError("至少要给出两个不同的答案")
	}
	r.mu.Lock()
	r.choices = choices
	r.mu.Unlock()
	return "答案会显示在你的话下面。现在只写要问的那句话，不要把答案再列一遍", nil
}

func (r *run) recommend(_ context.Context, args json.RawMessage) (string, error) {
	var in protocol.Picks
	if err := parse(args, &in); err != nil {
		return "", err
	}
	out := protocol.Picks{}
	for _, v := range in.Compare[:min(len(in.Compare), maxCompare)] {
		out.Compare = append(out.Compare, clip(strings.TrimSpace(v), maxLabel))
	}
	dropped := false
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, v := range in.Items {
		if v.Title = clip(strings.TrimSpace(v.Title), maxLabel); v.Title == "" || len(out.Items) == maxPicks {
			continue
		}
		if !slices.Contains(protocol.PickKinds, v.Kind) {
			v.Kind = "thing"
		}
		if v.URL != "" && !r.met(v.URL) {
			// 模型写的网址可能是编的，只留这次真的见过的。
			v.URL, dropped = "", true
		}
		v.Note, v.Reason = clip(strings.TrimSpace(v.Note), maxLabel), clip(strings.TrimSpace(v.Reason), maxReason)
		// 项数对不上时补空，否则后面几项会错位。
		values := make([]string, len(out.Compare))
		for i := range values {
			if i < len(v.Values) {
				values[i] = clip(strings.TrimSpace(v.Values[i]), maxLabel)
			}
		}
		v.Values = values
		out.Items = append(out.Items, v)
	}
	if len(out.Items) == 0 {
		return "", toolError("没有写明推荐什么")
	}
	r.picks = &out
	if dropped {
		return "会显示在你的话下面。有的网址不是这次查到的，已经去掉。现在只写一句开场白，不要把它们再列一遍", nil
	}
	return "会显示在你的话下面。现在只写一句开场白，不要把它们再列一遍", nil
}

// met 判断本轮有没有见过这个网址，对方自己发的也算。调用方持有 r.mu。
func (r *run) met(url string) bool {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return false
	}
	if _, ok := r.seen[url]; ok || strings.Contains(r.req.Text, url) {
		return true
	}
	return slices.ContainsFunc(r.process.steps, func(s protocol.Step) bool {
		return slices.ContainsFunc(s.Sources, func(v Source) bool { return v.URL == url })
	})
}

// Substep 在回答过程里显示工具自己做的一步，例如外部智能体运行的命令。同一个 step.ID 再次调用时更新它。
func Substep(ctx context.Context, step protocol.Step) {
	a, ok := ctx.Value(activeKey{}).(active)
	if !ok {
		return
	}
	step.ID, step.Kind, step.Icon = a.id+"/"+step.ID, protocol.StepTool, cmp.Or(step.Icon, protocol.IconTool)
	a.run.show(func(p *process) *protocol.Step { return p.put(step) })
}
