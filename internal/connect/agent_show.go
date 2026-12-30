package connect

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/VOD-Studio/mofubot/internal/assistant"
	"github.com/VOD-Studio/mofubot/protocol"
)

const (
	// maxOutput 与 maxDiff 是展示的输出和改动的长度，输出留末尾，改动留开头。
	maxOutput = 4000
	maxDiff   = 8000
	maxFiles  = 20
	// maxCompared 以上的行数不逐行比较，只列出删去和新增的部分。
	maxCompared = 2000
)

type acpEntry struct {
	Content string `json:"content"`
	Status  string `json:"status"`
}

// planStep 把智能体的计划换成展示的步骤。
func planStep(entries []acpEntry) protocol.Step {
	step := protocol.Step{ID: "plan", Title: "列计划", Icon: protocol.IconPlan, Status: "ok"}
	for _, v := range entries[:min(len(entries), maxFiles)] {
		step.Plan = append(step.Plan, protocol.PlanItem{Title: clip(v.Content, 200), Status: map[string]string{"in_progress": "running", "completed": "ok"}[v.Status]})
	}
	return step
}

// acpIcons 是动作种类对应的图标。
var acpIcons = map[string]string{
	"read": protocol.IconRead, "edit": protocol.IconEdit, "delete": protocol.IconEdit, "move": protocol.IconEdit,
	"search": protocol.IconSearch, "execute": protocol.IconRun, "fetch": protocol.IconWeb,
}

// shown 更新一个动作展示的样子。智能体每次只说有变化的部分，其余沿用上一次的。
func (c *session) shown(t *task, content json.RawMessage, call acpCall) (protocol.Step, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	i, ok := t.calls[call.ID]
	if !ok || call.ID == "" {
		return protocol.Step{}, false
	}
	run, step := t.run.Steps[i], t.steps[call.ID]
	step.ID, step.Title, step.Status = call.ID, run.Title, map[string]string{"completed": "ok", "failed": "error"}[run.Status]
	if step.Status == "" {
		step.Status = "running"
	}
	if icon := acpIcons[run.Kind]; icon != "" {
		step.Icon = icon
	}
	if command := commandOf(call.Input); command != "" {
		step.Detail = clip(command, 200)
	}
	var parts []struct {
		Type    string `json:"type"`
		Content struct {
			Text string `json:"text"`
		} `json:"content"`
		Path string `json:"path"`
		Old  string `json:"oldText"`
		New  string `json:"newText"`
	}
	if json.Unmarshal(content, &parts) == nil && len(parts) > 0 {
		var output strings.Builder
		step.Files = nil
		for _, p := range parts {
			switch {
			case p.Type == "content":
				output.WriteString(p.Content.Text)
			case p.Type == "diff" && len(step.Files) < maxFiles:
				step.Files = append(step.Files, change(c.relative(p.Path), p.Old, p.New))
			}
		}
		step.Output, step.Omitted = "", 0
		// 读到的文件和网页内容很长，也不是对方要看的，只展示命令的输出。
		if run.Kind == "execute" {
			step.Output, step.Omitted = tail(output.String())
		}
	}
	t.steps[call.ID] = step
	return step, true
}

// settleSteps 在任务结束后收好没有说明结果的动作。
func settleSteps(t *task, done bool) {
	for _, step := range t.steps {
		if step.Status == "running" {
			step.Status = "stopped"
			if done {
				step.Status = "ok"
			}
			assistant.Substep(t.ctx, step)
		}
	}
}

// relative 去掉工作文件夹，不把服务器上的完整路径告诉别人。
func (c *session) relative(path string) string {
	if rest, err := filepath.Rel(c.dir, path); err == nil && c.dir != "" && filepath.IsLocal(rest) {
		return rest
	}
	return filepath.Base(path)
}

func commandOf(input json.RawMessage) string {
	var in struct {
		Command json.RawMessage `json:"command"`
	}
	if json.Unmarshal(input, &in) != nil {
		return ""
	}
	var text string
	if json.Unmarshal(in.Command, &text) == nil {
		return text
	}
	var words []string
	_ = json.Unmarshal(in.Command, &words)
	return strings.Join(words, " ")
}

// tail 留下输出的末尾，返回前面省略的行数。
func tail(text string) (string, int) {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= maxOutput {
		return text, 0
	}
	rest := string(runes[len(runes)-maxOutput:])
	// 从完整的一行开始，只有一行时照样截断。
	if _, after, ok := strings.Cut(rest, "\n"); ok {
		rest = after
	}
	return rest, strings.Count(text, "\n") - strings.Count(rest, "\n")
}

// change 比较改动前后的内容。
func change(path, before, after string) protocol.FileChange {
	out := protocol.FileChange{Path: clip(path, 300)}
	var diff strings.Builder
	for _, line := range compare(lines(before), lines(after)) {
		switch line[0] {
		case '+':
			out.Added++
		case '-':
			out.Removed++
		}
		diff.WriteString(line + "\n")
	}
	out.Diff = clip(strings.TrimSuffix(diff.String(), "\n"), maxDiff)
	return out
}

func lines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// contextLines 是改动前后各保留几行没有变的内容。
const contextLines = 3

// compare 逐行比较，每行以 +、- 或空格开头，离改动远的行不列出。
func compare(a, b []string) []string {
	head := 0
	for head < len(a) && head < len(b) && a[head] == b[head] {
		head++
	}
	end := 0
	for end < len(a)-head && end < len(b)-head && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	x, y := a[head:len(a)-end], b[head:len(b)-end]
	var out []string
	add := func(mark string, lines []string) {
		for _, v := range lines {
			out = append(out, mark+v)
		}
	}
	add(" ", a[max(head-contextLines, 0):head])
	if len(x) > maxCompared || len(y) > maxCompared || len(x)*len(y) > maxCompared*maxCompared/4 {
		add("-", x)
		add("+", y)
	} else {
		out = append(out, common(x, y)...)
	}
	add(" ", a[len(a)-end:len(a)-end+min(end, contextLines)])
	return out
}

// common 按最长公共子序列比较。
func common(x, y []string) (out []string) {
	size := make([][]int, len(x)+1)
	for i := range size {
		size[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				size[i][j] = size[i+1][j+1] + 1
			} else {
				size[i][j] = max(size[i+1][j], size[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			out = append(out, " "+x[i])
			i, j = i+1, j+1
		case i < len(x) && (j == len(y) || size[i+1][j] >= size[i][j+1]):
			out = append(out, "-"+x[i])
			i++
		default:
			out = append(out, "+"+y[j])
			j++
		}
	}
	return out
}
