// 示例插件：掷骰子、抽签、备忘、计算、换算和随机选择。
//
// 打包方式见 README.md。
package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

const maxNotes = 100

var (
	removal = regexp.MustCompile(`^(?:del|删)\s*(\d{1,4})$`)
	rolls   = regexp.MustCompile(`^(?i)(\d{0,3})d(\d{1,6})(?:\s*([+-])\s*(\d{1,6}))?$`)
)

type toolbox struct {
	sides    int
	fortunes []string
	zone     *time.Location
	host     *plugin.Host
}

// memos 是每个人自己的备忘，都放在 memoKey 这一条里。
var memos = plugin.Collection[[]string]{Name: "memos", Scope: plugin.PerUser}

const memoKey = "all"

// migrate 把 1.4.2 之前写在文件里的备忘搬进存储，文件里的键是“网站/说话的人”。文件留着，换回旧版时还能用。
func migrate(ctx context.Context, h *plugin.Host, _ int, p plugin.InitializeParams) error {
	raw, err := os.ReadFile(filepath.Join(p.DataDir, "notes.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var notes map[string][]string
	if err := json.Unmarshal(raw, &notes); err != nil {
		return err
	}
	for key, list := range notes {
		if site, who, ok := strings.Cut(key, "/"); ok && len(list) > 0 {
			if err := memos.PutFor(ctx, h, plugin.Owner{SiteID: site, ID: who}, memoKey, list); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *toolbox) init(_ context.Context, h *plugin.Host, p plugin.InitializeParams) error {
	b.host = h
	sides, _ := p.Config["sides"].(float64)
	b.sides = max(int(sides), 2)
	fortunes, _ := p.Config["fortunes"].(string)
	b.fortunes = strings.FieldsFunc(fortunes, func(r rune) bool { return r == '，' || r == ',' })
	if len(b.fortunes) == 0 {
		return errors.New("请至少填写一条签文")
	}
	hours, _ := p.Config["zone"].(float64)
	b.zone = time.FixedZone("", int(hours*3600))
	return nil
}

func (b *toolbox) roll(_ context.Context, raw json.RawMessage, _ plugin.Scope) (plugin.Result, error) {
	in := struct{ Count, Sides, Bonus int }{1, b.sides, 0}
	if err := json.Unmarshal(raw, &in); err != nil {
		return plugin.Result{}, err
	}
	if in.Count < 1 || in.Count > 20 || in.Sides < 2 {
		return plugin.Result{}, errors.New("骰子数量为 1-20，面数至少为 2")
	}
	points, total := make([]string, in.Count), 0
	for i := range points {
		n := rand.IntN(in.Sides) + 1 // #nosec G404 -- 游戏用途
		points[i], total = fmt.Sprint(n), total+n
	}
	text := "点数 " + strings.Join(points, "、")
	if in.Bonus != 0 {
		text += fmt.Sprintf("，加值 %+d", in.Bonus)
	}
	return plugin.Result{Text: fmt.Sprintf("%s，合计 %d", text, total+in.Bonus)}, nil
}

func (b *toolbox) draw(_ context.Context, _ string, s plugin.Scope) (plugin.Result, error) {
	return plugin.Result{Text: "你今天抽到了：" + b.fortune(s, time.Now())}, nil
}

// fortune 让同一个人在同一天抽到的签不变，不用保存。不知道是谁时每次都随机。
func (b *toolbox) fortune(s plugin.Scope, now time.Time) string {
	if s.Speaker == "" {
		return b.fortunes[rand.IntN(len(b.fortunes))] // #nosec G404 -- 游戏用途
	}
	sum := sha256.Sum256([]byte(s.SiteID + "/" + s.Speaker + "/" + now.In(b.zone).Format(time.DateOnly)))
	return b.fortunes[binary.BigEndian.Uint64(sum[:])%uint64(len(b.fortunes))]
}

func (b *toolbox) addNote(ctx context.Context, raw json.RawMessage, s plugin.Scope) (plugin.Result, error) {
	var in struct{ Text string }
	if err := json.Unmarshal(raw, &in); err != nil {
		return plugin.Result{}, err
	}
	return b.save(ctx, in.Text, s)
}

func (b *toolbox) save(ctx context.Context, text string, s plugin.Scope) (plugin.Result, error) {
	switch text = strings.TrimSpace(text); {
	case s.Speaker == "":
		return plugin.Result{}, errors.New("不知道是谁要记备忘")
	case text == "":
		return plugin.Result{}, errors.New("备忘内容不能为空")
	}
	return plugin.Result{Text: "已记下"}, memos.Update(ctx, b.host, memoKey, func(list *[]string) error {
		if len(*list) >= maxNotes {
			return fmt.Errorf("最多记 %d 条，先用“/memo del 序号”去掉几条", maxNotes)
		}
		*list = append(*list, text)
		return nil
	})
}

func (b *toolbox) listNotes(ctx context.Context, _ json.RawMessage, s plugin.Scope) (plugin.Result, error) {
	var notes []string
	if s.Speaker != "" {
		var err error
		if notes, _, err = memos.Get(ctx, b.host, memoKey); err != nil {
			return plugin.Result{}, err
		}
	}
	if len(notes) == 0 {
		return plugin.Result{Text: "还没有备忘"}, nil
	}
	lines := make([]string, len(notes))
	for i, v := range notes {
		lines[i] = fmt.Sprintf("%d. %s", i+1, v)
	}
	return plugin.Result{Text: strings.Join(lines, "\n")}, nil
}

// memo 是 /memo 命令：不带内容时列出，“del 序号”去掉一条，其余当作要记的内容。
func (b *toolbox) memo(ctx context.Context, args string, s plugin.Scope) (plugin.Result, error) {
	if args == "" {
		return b.listNotes(ctx, nil, s)
	}
	m := removal.FindStringSubmatch(args)
	if m == nil {
		return b.save(ctx, args, s)
	}
	n, _ := strconv.Atoi(m[1])
	return plugin.Result{Text: "删掉了"}, memos.Update(ctx, b.host, memoKey, func(list *[]string) error {
		if n < 1 || n > len(*list) {
			return errors.New("没有这一条，发 /memo 看序号")
		}
		*list = slices.Delete(*list, n-1, n)
		return nil
	})
}

// dice 是 /dice 命令，写法与跑团习惯相同，例如 2d20+3。
func (b *toolbox) dice(ctx context.Context, args string, s plugin.Scope) (plugin.Result, error) {
	in := map[string]int{}
	if args != "" {
		m := rolls.FindStringSubmatch(args)
		if m == nil {
			return plugin.Result{}, errors.New("写成 2d6 或 1d20+3 这样，前面是个数，d 后面是面数")
		}
		in["count"], _ = strconv.Atoi(cmp.Or(m[1], "1"))
		in["sides"], _ = strconv.Atoi(m[2])
		in["bonus"], _ = strconv.Atoi(m[3] + m[4])
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return plugin.Result{}, err
	}
	return b.roll(ctx, raw, s)
}

func decodeToolArguments(raw json.RawMessage, dst any) error {
	if len(raw) > 24<<10 {
		return errors.New("工具参数太长了")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return errors.New("工具参数格式不对")
	}
	return nil
}

func main() { newPlugin().Serve() }

func newPlugin() *plugin.Plugin {
	b := &toolbox{}
	return &plugin.Plugin{
		Migrate: migrate, Init: b.init,
		Tools: []plugin.Tool{
			{ToolInfo: plugin.ToolInfo{Name: "roll", Title: "Roll dice", Locales: map[string]string{"zh": "掷骰子", "ja": "サイコロを振る"}, ReadOnly: true, Description: "掷出真正随机的骰子。需要随机数时也可以使用。",
				Parameters: json.RawMessage(`{"type":"object","properties":{"count":{"type":"integer","minimum":1,"maximum":20},"sides":{"type":"integer","minimum":2},"bonus":{"type":"integer","description":"加在合计上的数，可以是负数"}}}`)}, Run: b.roll},
			{ToolInfo: plugin.ToolInfo{Name: "list_notes", Title: "Read memos", Locales: map[string]string{"zh": "查看备忘", "ja": "メモを見る"}, ReadOnly: true, Description: "列出对方以前记下的备忘。"}, Run: b.listNotes},
			{ToolInfo: plugin.ToolInfo{Name: "add_note", Title: "Add a memo", Locales: map[string]string{"zh": "记下备忘", "ja": "メモを残す"}, OwnData: true, Description: "替对方记下一条备忘，以后可以查看。能更新待办时用待办，不用这个。",
				Parameters: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string","title":"内容"}},"required":["text"]}`)}, Run: b.addNote},
			{ToolInfo: plugin.ToolInfo{Name: "calc", Title: "Calculate", Locales: map[string]string{"zh": "计算", "ja": "計算"}, ReadOnly: true, Description: "计算数值表达式，支持括号、一元正负号、加减乘除和科学计数法。",
				Parameters: json.RawMessage(`{"type":"object","properties":{"expression":{"type":"string","maxLength":512,"description":"例如 -(2+3)*1.5"}},"required":["expression"]}`)}, Run: calculateTool},
			{ToolInfo: plugin.ToolInfo{Name: "convert", Title: "Convert units", Locales: map[string]string{"zh": "单位换算", "ja": "単位換算"}, ReadOnly: true, Description: "换算常用长度、质量、温度、容量和时间单位。",
				Parameters: json.RawMessage(`{"type":"object","properties":{"value":{"type":"number"},"from":{"type":"string","description":"原单位，例如 km"},"to":{"type":"string","description":"目标单位，例如 m"}},"required":["value","from","to"]}`)}, Run: convertTool},
			{ToolInfo: plugin.ToolInfo{Name: "choose", Title: "Pick at random", Locales: map[string]string{"zh": "随机选择", "ja": "ランダムに選ぶ"}, ReadOnly: true, Description: "在用户要求随机选择时，从提供的候选中随机选一个。",
				Parameters: json.RawMessage(`{"type":"object","properties":{"options":{"type":"array","minItems":2,"maxItems":20,"items":{"type":"string","minLength":1,"maxLength":80}}},"required":["options"]}`)}, Run: chooseTool},
		},
		Commands: []plugin.Command{
			{CommandInfo: plugin.CommandInfo{Name: "draw", Aliases: []string{"抽签"}, Description: "Draw today's fortune", Locales: map[string]string{"zh": "抽今天的签", "ja": "今日のおみくじを引く"}}, Run: b.draw},
			{CommandInfo: plugin.CommandInfo{Name: "dice", Aliases: []string{"骰子"}, Description: "Roll dice, for example 2d20+3", Locales: map[string]string{"zh": "掷骰子，后面可以写 2d20+3", "ja": "サイコロを振る。2d20+3 のようにも書ける"}}, Run: b.dice},
			{CommandInfo: plugin.CommandInfo{Name: "memo", Aliases: []string{"备忘"}, Description: "Your memos; write something to add one, or “del 1” to remove the first", Locales: map[string]string{"zh": "看自己的备忘，后面写内容就是记下来，写“del 1”去掉第一条", "ja": "自分のメモを見る。続けて書くと保存、「del 1」で一つ目を消す"}}, Run: b.memo},
			{CommandInfo: plugin.CommandInfo{Name: "calc", Aliases: []string{"计算"}, Description: "Do the arithmetic, for example /calc (2+3)*4", Locales: map[string]string{"zh": "计算四则运算，例如 /calc (2+3)*4", "ja": "四則演算。例：/calc (2+3)*4"}}, Run: calculateCommand},
			{CommandInfo: plugin.CommandInfo{Name: "convert", Aliases: []string{"换算"}, Description: "Convert common units, for example /convert 5 km m", Locales: map[string]string{"zh": "换算常用单位，例如 /convert 5 km m", "ja": "単位を換算。例：/convert 5 km m"}}, Run: convertCommand},
			{CommandInfo: plugin.CommandInfo{Name: "choose", Aliases: []string{"选择"}, Description: "Pick one of several options, for example /choose tea | coffee", Locales: map[string]string{"zh": "从多个候选中随机选一个，例如 /choose 茶 | 咖啡", "ja": "候補から一つ選ぶ。例：/choose お茶 | コーヒー"}}, Run: chooseCommand},
		},
	}
}
