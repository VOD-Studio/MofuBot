package exam

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestCompareOnlyScoresInBothSnapshots(t *testing.T) {
	var before []Result
	if err := json.Unmarshal([]byte(`[
		{"name":"问候现在改为观察","passed":3,"runs":3},
		{"name":"这次才开始计分","spoke":0,"runs":3},
		{"name":"有进步","passed":0,"runs":3},
		{"name":"有退步","passed":3,"runs":3}
	]`), &before); err != nil {
		t.Fatal(err)
	}
	after := []Result{
		{Name: "问候现在改为观察", Spoke: new(0), Runs: 3},
		{Name: "这次才开始计分", Passed: new(3), Runs: 3},
		{Name: "有进步", Passed: new(1), Runs: 2},
		{Name: "有退步", Passed: new(1), Runs: 2},
		{Name: "新题", Passed: new(3), Runs: 3},
	}
	better, worse := Compare(before, after)
	if !slices.Equal(better, []string{"有进步"}) || !slices.Equal(worse, []string{"有退步"}) {
		t.Fatalf("只应对照两次都计分的题目：变好 %v，变差 %v", better, worse)
	}
}
