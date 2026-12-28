#!/usr/bin/env bash
set -euo pipefail

go=false web=false cover=false image=false vulnerabilities=false

run_all() {
  go=true web=true cover=true image=true vulnerabilities=true
}

if [[ $# -ne 2 || -z $1 || -z $2 ]]; then
  printf '无法确定完整的比较范围，运行全部检查。\n' >&2
  run_all
elif ! base=$(git rev-parse --verify --quiet --end-of-options "$1^{commit}") ||
     ! head=$(git rev-parse --verify --quiet --end-of-options "$2^{commit}"); then
  printf '找不到比较范围的提交，运行全部检查。\n' >&2
  run_all
else
  changes=$(mktemp "${TMPDIR:-/tmp}/mofubot-ci-plan.XXXXXX")
  trap 'rm -f -- "$changes"' EXIT
  # 先确认 diff 完整成功，再按 NUL 读路径；移动按删除和新增分别归类。
  if git diff --no-ext-diff --no-textconv --ignore-submodules=none --no-relative \
      --no-renames --name-only -z "$base" "$head" -- > "$changes"; then
    while IFS= read -r -d '' path; do
      case "$path" in
        scripts/changelog/*)
          go=true web=true vulnerabilities=true
          ;;
        scripts/release-notes.sh)
          web=true
          ;;
        .github/workflows/*|.github/actions/*|.github/actionlint.yaml|scripts/*|Makefile|\
        go.mod|go.sum|go.work|go.work.sum|package.json|pnpm-lock.yaml|pnpm-workspace.yaml|.npmrc|patches/*)
          run_all
          break
          ;;
        changes/*|README.md|README.zh-CN.md|CONTRIBUTING.md|AGENTS.md|CHANGELOG.md|SECURITY.md|LICENSE|\
        .github/CODEOWNERS|.github/ISSUE_TEMPLATE/*|.github/PULL_REQUEST_TEMPLATE.md)
          ;;
        cover/*)
          cover=true
          ;;
        Dockerfile|Dockerfile.dockerignore|.dockerignore)
          image=true
          ;;
        .golangci.yml)
          go=true
          ;;
        site/package.json)
          # pnpm audit 扫描整个工作区，即使包不进主镜像。
          web=true vulnerabilities=true
          ;;
        site/*|docs/*|protocol/README.md|sdk/plugin/README.md|biome.json|biome.jsonc|.gitignore)
          web=true
          ;;
        web/*|logo/*|changelog/*|changelog.go|internal/*|protocol/*|plugins/*/plugin.json|\
        examples/*/plugin.json|sdk/typescript/package.json)
          # Go 内嵌前端和日志；站点也读取日志、人设和插件清单，Web 测试会核对服务端译文。
          go=true web=true image=true vulnerabilities=true
          ;;
        sdk/typescript/src/*)
          # 管理后台和插件前端直接引用 SDK 源码，Dockerfile 也会复制它。
          go=true web=true image=true
          ;;
        sdk/typescript/*)
          go=true web=true
          ;;
        cmd/*|conformance/*|examples/*|plugins/*|sdk/go/*|sdk/plugin/*)
          go=true image=true vulnerabilities=true
          # 根目录的 Biome 检查不限于前端目录。
          case "$path" in
            *.json|*.jsonc|*.js|*.jsx|*.mjs|*.cjs|*.ts|*.tsx|*.mts|*.cts|*.css|\
            *.graphql|*.gql|*.html|*.astro|*.svelte|*.vue) web=true ;;
          esac
          ;;
        *)
          printf '未分类的路径 %q，运行全部检查。\n' "$path" >&2
          run_all
          break
          ;;
      esac
    done < "$changes"
  else
    printf '无法读取完整的差异，运行全部检查。\n' >&2
    run_all
  fi
fi

printf '%s\n' "go=$go" "web=$web" "cover=$cover" "image=$image" "vulnerabilities=$vulnerabilities"
