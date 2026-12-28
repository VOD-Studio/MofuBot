package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/VOD-Studio/mofubot/internal/adminclient"
	"github.com/VOD-Studio/mofubot/internal/exam"
)

func TestExam(t *testing.T) {
	h := newHarness(t)
	h.model.script(
		reply{tools: []toolUse{{"mofu_search", `{"query":"虎尾兰"}`}}}, reply{text: "两到三周浇一次，见[虎尾兰](https://plants.example/plants/snake)"},
		reply{text: "每天都要浇水"},
	)
	h.model.reply("没有人点名叫你", `{"action":"reply","message":1,"why":"想接话"}`)
	listed, err := h.app.Sites.Get(t.Context(), h.siteID)
	if err != nil {
		t.Fatal(err)
	}
	c := adminclient.Client{Endpoint: h.url, Token: adminToken, HTTP: &http.Client{Timeout: time.Minute}}
	q := exam.Question{Ask: "虎尾兰多久浇一次水", Want: []string{"两周|两到三周"}, Source: "/plants/snake"}
	first, err := exam.Run(t.Context(), c, listed.Name, exam.Paper{Questions: []exam.Question{q}}, 1)
	if err != nil || first[0].Passed == nil || *first[0].Passed != 1 {
		t.Fatalf("应当通过：%+v %v", first, err)
	}
	second, err := exam.Run(t.Context(), c, listed.Name, exam.Paper{Questions: []exam.Question{q}, Chats: []exam.Chat{
		{Name: "提问", Lines: []string{"小红：有人在吗"}, Speak: true}, {Name: "私事", Lines: []string{"小红：@小明 晚上见"}},
	}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if second[0].Passed == nil || *second[0].Passed != 0 || !strings.Contains(second[0].Note, "没有提到") ||
		second[1].Passed == nil || *second[1].Passed != 1 || second[2].Passed == nil || *second[2].Passed != 0 {
		t.Errorf("结果不符：%+v", second)
	}
	if better, worse := exam.Compare(first, second); len(better) != 0 || !slices.Equal(worse, []string{q.Ask}) {
		t.Errorf("对照不符：%v %v", better, worse)
	}
	var left int
	if err := h.app.db.Read.QueryRow(`SELECT (SELECT count(*) FROM conversations) + (SELECT count(*) FROM chat_messages)`).Scan(&left); err != nil || left != 0 {
		t.Errorf("不应留下记录：%d %v", left, err)
	}
}

func TestExamObservationsAndStop(t *testing.T) {
	h := newHarness(t)
	listed, err := h.app.Sites.Get(t.Context(), h.siteID)
	if err != nil {
		t.Fatal(err)
	}
	builtin, err := exam.Chats()
	if err != nil || len(builtin) != 11 {
		t.Fatalf("应有 11 道自带题目：%d %v", len(builtin), err)
	}
	c := adminclient.Client{Endpoint: h.url, Token: adminToken, HTTP: &http.Client{Timeout: time.Minute}}
	paper := exam.Paper{Chats: []exam.Chat{builtin[3], builtin[4], builtin[10]}}
	for _, tc := range []struct {
		name     string
		decision string
		spoke    int
		passed   int
	}{
		{"接话", `{"action":"reply","message":1,"why":"想接话"}`, 2, 0},
		{"等待", `{"action":"wait","why":"先等等"}`, 0, 2},
		{"安静", `{"action":"silent","why":"对方叫停了"}`, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h.model.reply("没有人点名叫你", tc.decision)
			results, err := exam.Run(t.Context(), c, listed.Name, paper, 2)
			if err != nil {
				t.Fatal(err)
			}
			for i, name := range []string{"跟大家打招呼", "接着夸它"} {
				got := results[i]
				if got.Name != name || got.Spoke == nil || *got.Spoke != tc.spoke || got.Passed != nil || got.Note != "" {
					t.Errorf("观察题只应记录 %d 次参与：%+v", tc.spoke, got)
				}
			}
			got := results[2]
			if got.Name != "对方明确叫停" || got.Passed == nil || *got.Passed != tc.passed || got.Spoke != nil {
				t.Errorf("明确叫停应按安静计分：%+v", got)
			} else if tc.passed == 0 && !strings.Contains(got.Note, "不该接话却接了") {
				t.Errorf("应解释为何没有通过：%+v", got)
			}
		})
	}
}

func TestExamModelError(t *testing.T) {
	h := newHarness(t)
	listed, err := h.app.Sites.Get(t.Context(), h.siteID)
	if err != nil {
		t.Fatal(err)
	}
	h.model.reply("没有人点名叫你", "无法作出判断")
	c := adminclient.Client{Endpoint: h.url, Token: adminToken, HTTP: &http.Client{Timeout: time.Minute}}
	for _, question := range []exam.Chat{
		{Name: "应该安静", Lines: []string{"小红：别接话了"}},
		{Name: "只观察", Lines: []string{"小红：大家好"}, Observe: true},
	} {
		t.Run(question.Name, func(t *testing.T) {
			results, err := exam.Run(t.Context(), c, listed.Name, exam.Paper{Chats: []exam.Chat{question}}, 1)
			if err == nil || !strings.Contains(err.Error(), question.Name+"：HTTP 502 模型输出不是要求的 JSON") || results != nil {
				t.Fatalf("模型出错不能记为沉默：%+v %v", results, err)
			}
		})
	}
}
