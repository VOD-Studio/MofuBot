// Package exam 用一组固定的题目检查回答质量，换模型或改提示词前后可以对照。
//
// 题目有两类：网站的问题看回答里有没有该有的内容和出处；群聊片段检查或观察它会不会接话。
// 判断只比较文字，不请模型打分，因此同样的回答总是得到同样的结果。
package exam

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/VOD-Studio/mofubot/internal/adminclient"
	"github.com/VOD-Studio/mofubot/internal/chat"
)

// Question 是一个网站的问题，以未登录访客的身份提问。
type Question struct {
	Ask string `json:"ask"`
	// Want 的每一项都要出现在回答里，用“|”隔开的几种说法有一种就行。
	Want []string `json:"want,omitempty"`
	// Avoid 的任何一项都不能出现在回答里。
	Avoid []string `json:"avoid,omitempty"`
	// Source 是出处地址里应有的一段，空表示不检查。
	Source string `json:"source,omitempty"`
}

// Chat 是一段群聊，每行是“名字：内容”，名字写“我”表示 MofuBot 自己说的。
type Chat struct {
	Name  string   `json:"name"`
	Lines []string `json:"lines"`
	// Speak 表示看完之后应该接话；Observe 为真时不计分。
	Speak   bool `json:"speak"`
	Observe bool `json:"observe,omitempty"`
}

// Paper 是一份题目。
type Paper struct {
	Questions []Question `json:"questions"`
	Chats     []Chat     `json:"chats"`
}

//go:embed chats.json
var builtin []byte

// Chats 返回自带的群聊片段。
func Chats() (list []Chat, err error) {
	return list, json.Unmarshal(builtin, &list)
}

// Result 是一道题的结果。
type Result struct {
	Name string `json:"name"`
	// Passed 是 Runs 次里通过的次数，只用于计分题。
	Passed *int `json:"passed,omitempty"`
	Runs   int  `json:"runs"`
	// Spoke 是 Runs 次里接话的次数，只用于观察题。
	Spoke *int `json:"spoke,omitempty"`
	// Note 是最近一次没有通过的原因。
	Note string `json:"note,omitempty"`
}

// Answer 是后台接口对一个问题的回答。
type Answer struct {
	Text string `json:"text"`
	// Sources 是出处的地址。
	Sources []string `json:"sources"`
}

// parallel 是同时进行的题数，避免触发模型服务的频率限制。
const parallel = 3

// Run 把每道题做 runs 次，按题目的顺序返回结果。
func Run(ctx context.Context, c adminclient.Client, siteName string, paper Paper, runs int) ([]Result, error) {
	current, err := c.Site(ctx, siteName)
	if err != nil {
		return nil, err
	}
	base := "/v1/admin/sites/" + current.ID
	type task struct {
		name    string
		observe bool
		// check 返回这次是否应计入次数，以及计分题没有通过的原因。
		check func() (bool, string, error)
	}
	tasks := make([]task, 0, len(paper.Questions)+len(paper.Chats))
	for _, q := range paper.Questions {
		tasks = append(tasks, task{name: q.Ask, check: func() (bool, string, error) {
			var a Answer
			if err := c.Call(ctx, http.MethodPost, base+"/answers", map[string]string{"text": q.Ask}, &a); err != nil {
				return false, "", err
			}
			note := q.check(a)
			return note == "", note, nil
		}})
	}
	for _, v := range paper.Chats {
		lines, err := v.parse()
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task{name: v.Name, observe: v.Observe, check: func() (bool, string, error) {
			var d chat.Judgement
			if err := c.Call(ctx, http.MethodPost, base+"/judgements", map[string]any{"lines": lines}, &d); err != nil {
				return false, "", err
			}
			counted, note := v.check(d)
			return counted, note, nil
		}})
	}
	results := make([]Result, len(tasks))
	failures := make([]error, len(tasks))
	slots := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for i, t := range tasks {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			result := &results[i]
			result.Name, result.Runs = t.name, runs
			var count int
			if t.observe {
				result.Spoke = &count
			} else {
				result.Passed = &count
			}
			for range runs {
				counted, note, err := t.check()
				if err != nil {
					failures[i] = fmt.Errorf("%s：%w", t.name, err)
					return
				}
				if counted {
					count++
				} else if note != "" {
					result.Note = note
				}
			}
		})
	}
	wg.Wait()
	for _, err := range failures {
		if err != nil {
			return nil, err
		}
	}
	return results, nil
}

func (q Question) check(a Answer) string {
	for _, want := range q.Want {
		if !slices.ContainsFunc(strings.Split(want, "|"), func(v string) bool { return strings.Contains(a.Text, v) }) {
			return fmt.Sprintf("没有提到“%s”：%s", want, short(a.Text))
		}
	}
	for _, avoid := range q.Avoid {
		if strings.Contains(a.Text, avoid) {
			return fmt.Sprintf("不应提到“%s”：%s", avoid, short(a.Text))
		}
	}
	if q.Source != "" && !slices.ContainsFunc(a.Sources, func(v string) bool { return strings.Contains(v, q.Source) }) {
		return fmt.Sprintf("出处里没有 %s：%s", q.Source, strings.Join(a.Sources, " "))
	}
	return ""
}

func (c Chat) parse() ([]chat.NamedLine, error) {
	out := make([]chat.NamedLine, len(c.Lines))
	for i, line := range c.Lines {
		name, text, ok := strings.Cut(line, "：")
		if !ok {
			return nil, fmt.Errorf("%s：第 %d 行应写成“名字：内容”", c.Name, i+1)
		}
		out[i] = chat.NamedLine{Name: name, Text: text, Self: name == "我"}
	}
	return out, nil
}

func (c Chat) check(d chat.Judgement) (bool, string) {
	switch {
	case c.Observe:
		return d.Speak, ""
	case d.Speak == c.Speak:
		return true, ""
	case d.Speak:
		return false, "不该接话却接了：" + d.Why
	}
	return false, "该接话却没接：" + d.Why
}

func short(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return text
}

// Compare 对照上次的结果，返回变好和变差的题目。只比较两次都计分的题目。
func Compare(before, after []Result) (better, worse []string) {
	rate := func(r Result) float64 { return float64(*r.Passed) / float64(max(r.Runs, 1)) }
	old := map[string]float64{}
	for _, r := range before {
		if r.Passed != nil {
			old[r.Name] = rate(r)
		}
	}
	for _, r := range after {
		if r.Passed == nil {
			continue
		}
		was, ok := old[r.Name]
		switch now := rate(r); {
		case !ok || now == was:
		case now > was:
			better = append(better, r.Name)
		default:
			worse = append(worse, r.Name)
		}
	}
	return better, worse
}
