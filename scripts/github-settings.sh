#!/bin/sh
# 由仓库管理员运行，应用 CONTRIBUTING.md“仓库设置”里的全部设置。可以重复运行：同名规则会被更新，不会多出一条。
# 需要已登录的 gh 和 main 分支。
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
repo=repos/${1:-VOD-Studio/MofuBot}

gh api "$repo/branches/main" --silent # 没有 main 时在改动任何设置前退出

echo "默认分支设为 main，合并后自动删除分支，打开密钥扫描"
gh api -X PATCH "$repo" --silent --input - <<'JSON'
{
  "default_branch": "main",
  "delete_branch_on_merge": true,
  "security_and_analysis": {
    "secret_scanning": { "status": "enabled" },
    "secret_scanning_push_protection": { "status": "enabled" }
  }
}
JSON

for file in "$root"/.github/rulesets/*.json; do
	name=$(sed -n 's/^\t"name": "\(.*\)",$/\1/p' "$file")
	id=$(gh api "$repo/rulesets?includes_parents=false&per_page=100" --jq ".[] | select(.name == \"$name\") | .id")
	if [ -n "$id" ]; then
		echo "更新规则：$name"
		gh api -X PUT "$repo/rulesets/$id" --input "$file" --silent
	else
		echo "新建规则：$name"
		gh api -X POST "$repo/rulesets" --input "$file" --silent
	fi
done

echo "工作流默认只读，打开漏洞私密报告与依赖告警"
gh api -X PUT "$repo/actions/permissions/workflow" -f default_workflow_permissions=read -F can_approve_pull_request_reviews=false --silent
# 官网由 .github/workflows/site.yml 发布，已经启用时跳过
gh api "$repo/pages" --silent 2>/dev/null || gh api -X POST "$repo/pages" -f build_type=workflow --silent
gh api -X PUT "$repo/private-vulnerability-reporting" --silent
gh api -X PUT "$repo/vulnerability-alerts" --silent
echo "完成。镜像包的写权限只能在网页上设置，见 CONTRIBUTING.md。"
