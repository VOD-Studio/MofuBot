package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/VOD-Studio/mofubot/internal/config"
	"github.com/VOD-Studio/mofubot/internal/exam"
)

func TestTakeExamReportsObservations(t *testing.T) {
	var greetings atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/admin/sites", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"sites":[{"id":"test","name":"测试站"}]}`)
	})
	mux.HandleFunc("POST /v1/admin/sites/test/judgements", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Lines []struct {
				Name string `json:"name"`
				Text string `json:"text"`
				Self bool   `json:"self"`
			} `json:"lines"`
		}
		d := json.NewDecoder(r.Body)
		d.DisallowUnknownFields()
		if err := d.Decode(&in); err != nil || len(in.Lines) == 0 {
			t.Errorf("不应改变后台请求形态：%+v %v", in, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		speak := false
		switch in.Lines[len(in.Lines)-1].Text {
		case "大家晚上好呀，今天都忙什么呢":
			speak = greetings.Add(1) == 1
		case "还有座位吗":
			speak = true
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"speak": speak})
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	t.Setenv("MOFUBOT_ENDPOINT", server.URL)

	path := filepath.Join(t.TempDir(), "paper.json")
	if err := os.WriteFile(path, []byte(`{"chats":[
		{"name":"主动询问空位","lines":["小红：还有座位吗"],"speak":true},
		{"name":"私下约饭","lines":["小红：@小明 晚饭见"],"speak":false}
	]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	saved := strings.TrimSuffix(path, ".json") + ".result.json"
	if err := os.WriteFile(saved, []byte(`[
		{"name":"跟大家打招呼","passed":3,"runs":3},
		{"name":"接着夸它","passed":3,"runs":3},
		{"name":"主动询问空位","passed":0,"runs":3}
	]`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := takeExam(t.Context(), &config.Config{Addr: ":8787"}, []string{"测试站", path}, &out); err != nil {
		t.Fatalf("题目有不通过的情况仍应成功完成：%v", err)
	}
	for _, want := range []string{
		"○ 观察 1/3 次接话：跟大家打招呼", "○ 观察 0/3 次接话：接着夸它",
		"✓ 3/3 对方明确叫停", "✓ 3/3 主动询问空位", "✓ 3/3 私下约饭",
		"11 道计分题里 8 道每次都通过；2 道观察题不计分",
		"比上次好： 主动询问空位",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("输出缺少 %q：\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "比上次差") {
		t.Errorf("观察题不能拿来跟旧得分对比：\n%s", out.String())
	}

	var results []exam.Result
	if err := readJSON(saved, &results); err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if r.Name == "接着夸它" {
			if r.Spoke == nil || *r.Spoke != 0 || r.Passed != nil || r.Runs != examRuns {
				t.Errorf("快照应只保存观察结果：%+v", r)
			}
			return
		}
	}
	t.Fatal("快照缺少观察题")
}

func TestUpdaterEnvSet(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"主服务只配了更新器凭据", map[string]string{"MOFUBOT_UPDATER_TOKEN": "0123456789abcdef"}, false},
		{"主服务配了更新器地址与凭据", map[string]string{"MOFUBOT_UPDATER_URL": "http://mofubot-updater:8791", "MOFUBOT_UPDATER_TOKEN": "0123456789abcdef"}, false},
		{"更新器指定了目标容器", map[string]string{"MOFUBOT_UPDATER_TOKEN": "0123456789abcdef", "MOFUBOT_UPDATER_CONTAINER": "mofubot"}, true},
		{"更新器指定了监听地址", map[string]string{"MOFUBOT_UPDATER_ADDR": ":8791"}, true},
		{"空白值不算", map[string]string{"MOFUBOT_UPDATER_HEALTH_URL": "  "}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := updaterEnvSet(func(k string) string { return c.env[k] }); got != c.want {
				t.Fatalf("updaterEnvSet = %v, want %v", got, c.want)
			}
		})
	}
}
