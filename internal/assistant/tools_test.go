package assistant

import (
	"fmt"
	"slices"
	"testing"
)

func TestHiddenGroupsListsAllGroupsWithoutTruncatingAt20(t *testing.T) {
	tools := make([]Tool, 0, 35)
	for i := range 35 {
		tools = append(tools, Tool{
			Name:  fmt.Sprintf("op_%02d", i),
			Title: fmt.Sprintf("操作 %02d", i),
			Group: fmt.Sprintf("分组_%02d", i),
		})
	}
	groups := hiddenGroups(tools)
	if len(groups) != 35 {
		t.Fatalf("期望返回全部 35 个分组，实际为 %d", len(groups))
	}
	if !slices.Contains(groups, "分组_34") {
		t.Fatalf("末尾分组不应被截断：%v", groups)
	}
}

func TestFindToolsFallsBackToPartialGroupMatch(t *testing.T) {
	tools := []Tool{
		{Name: "post_admin_series", Title: "创建系列书", Group: "系列书管理", Description: "创建新的系列书"},
		{Name: "get_posts", Title: "文章列表", Group: "文章", Description: "读取文章"},
	}

	exact := findTools(tools, "创建", "系列书管理")
	if len(exact) != 1 || exact[0].Name != "post_admin_series" {
		t.Fatalf("精确分组筛选失败：%v", exact)
	}

	partial := findTools(tools, "创建", "系列")
	if len(partial) != 1 || partial[0].Name != "post_admin_series" {
		t.Fatalf("简称分组回退匹配失败：%v", partial)
	}
}
