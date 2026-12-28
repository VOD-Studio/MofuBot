#!/usr/bin/env bash
set -euo pipefail

scripts=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
plan=$scripts/ci-plan.sh
gate=$scripts/ci-gate.sh
jobs=(go web cover image vulnerabilities)

sandbox=$(mktemp -d "${TMPDIR:-/tmp}/mofubot-ci-test.XXXXXX")
trap 'rm -rf -- "$sandbox"' EXIT
# 即使从 Git 钩子运行，也不读写调用者的工作树、索引或本机 Git 配置。
git_env=$(git rev-parse --local-env-vars)
while IFS= read -r name; do unset "$name"; done <<< "$git_env"
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
mkdir -- "$sandbox/repo"
cd -- "$sandbox/repo"
git init -q --template=
git config user.name 'CI 测试'
git config user.email ci@example.invalid
git config diff.renames true
git commit -qm '测试基线' --allow-empty

expect_plan() {
  local label=$1 base=$2 head=$3 expected actual job
  shift 3
  expected=$(
    for job in "${jobs[@]}"; do
      if [[ " $* " == *" $job "* ]]; then
        printf '%s=true\n' "$job"
      else
        printf '%s=false\n' "$job"
      fi
    done
  )
  if ! actual=$("$plan" "$base" "$head" 2> "$sandbox/plan.err") || [[ $actual != "$expected" ]]; then
    printf '%s：检查计划不符\n预期：\n%s\n实际：\n%s\n' "$label" "$expected" "$actual" >&2
    cat -- "$sandbox/plan.err" >&2
    exit 1
  fi
}

add_files() {
  local path
  for path in "$@"; do
    if [[ $path == */* ]]; then mkdir -p -- "${path%/*}"; fi
    printf '测试内容\n' > "$path"
  done
  git add -- "$@"
  git commit -qm '测试路径'
}

expect_change() {
  local path=$1
  shift
  add_files "$path"
  expect_plan "$path" HEAD^ HEAD "$@"
}

expect_plan '无差异' HEAD HEAD
expect_plan '缺少基线' '' HEAD "${jobs[@]}"
expect_plan '新分支的全零基线' '0000000000000000000000000000000000000000' HEAD "${jobs[@]}"
expect_plan '基线不可用' missing-commit HEAD "${jobs[@]}"
expect_plan '目标提交无效' HEAD --help "${jobs[@]}"

expect_change README.md
expect_change README.zh-CN.md
expect_change CONTRIBUTING.md
expect_change CHANGELOG.md
expect_change 'site/src/pages/有 空格.astro' web
expect_change $'docs/说明\ncover/不是翻唱.md' web
expect_change protocol/README.md web
expect_change sdk/plugin/README.md web
expect_change cover/app.py cover
expect_change site/package.json web vulnerabilities
expect_change web/src/main.ts go web image vulnerabilities
expect_change logo/icon.svg go web image vulnerabilities
expect_change changelog/0.1.2/2026-12-26-fix.md go web image vulnerabilities
expect_change internal/changelog/changelog.go go web image vulnerabilities
expect_change scripts/changelog/main.go go web vulnerabilities
expect_change scripts/release-notes.sh web
expect_change internal/persona/avatars/mofu.webp go web image vulnerabilities
expect_change internal/httpapi/handler.go go web image vulnerabilities
expect_change plugins/meme/plugin.json go web image vulnerabilities
expect_change protocol/connect.go go web image vulnerabilities
expect_change sdk/plugin/plugin.go go image vulnerabilities
expect_change sdk/typescript/src/app.ts go web image
expect_change sdk/typescript/test/app.test.ts go web
expect_change changes/2026-12-28-widget.md
expect_change sdk/typescript/package.json go web image vulnerabilities
expect_change examples/plant-shop/exam.json go web image vulnerabilities
expect_change cmd/mofubot/main.go go image vulnerabilities
expect_change .dockerignore image
expect_change Dockerfile image
expect_change biome.json web
expect_change .gitignore web
expect_change .golangci.yml go
expect_change go.mod "${jobs[@]}"
expect_change package.json "${jobs[@]}"
expect_change pnpm-lock.yaml "${jobs[@]}"
expect_change Makefile "${jobs[@]}"
expect_change .github/workflows/ci.yml "${jobs[@]}"
expect_change scripts/ci-plan.sh "${jobs[@]}"
expect_change unknown/new-input.dat "${jobs[@]}"

add_files 'cover/service.py' 'site/src/pages/new.astro' Dockerfile.dockerignore
expect_plan '混合改动取并集' HEAD^ HEAD web cover image
source_path=$'cover/移出\n原文件.py'
add_files "$source_path"
git mv -- "$source_path" 'site/src/移入.astro'
git commit -qm '跨目录移动'
expect_plan '移动同时检查新旧目录' HEAD^ HEAD web cover
expect_plan '反向比较同样考虑新旧目录' HEAD HEAD^ web cover

# 在独立历史中重现发布 PR 误点 Update branch，再分别模拟三种合入结果。
(
  # shellcheck source=scripts/release-git.sh
  source "$scripts/release-git.sh"
  mkdir "$sandbox/release"
  cd "$sandbox/release"
  git init -q --template=
  git config user.name 'CI 测试'
  git config user.email ci@example.invalid
  email='41898282+github-actions[bot]@users.noreply.github.com'
  add_files changes/first.md
  base=$(git rev-parse HEAD)
  mkdir changelog
  git mv changes changelog/0.2.35
  tree=$(git write-tree)
  head=$(git -c user.email="$email" commit-tree "$tree" -p "$base" -m 'chore(release): 发布 v0.2.35')
  snapshot=$(git show -s --format='%P %T' "$head")
  merge=$(git commit-tree "$tree" -p "$base" -p "$head" -m '合并')
  squash=$(git commit-tree "$tree" -p "$base" -m '压缩')
  rebase=$(git commit-tree "$tree" -p "$base" -m '变基')
  verify_release_merge pull_request "$base" "$head" "$merge" "$snapshot"
  for result in "$merge" "$squash" "$rebase"; do
    verify_release_merge push "$base" "$head" "$result" "$snapshot"
  done
  if verify_release_merge pull_request "$base" "$head" "$squash" "$snapshot" ||
     verify_release_merge push "$base" "$squash" "$merge" "$snapshot" ||
     verify_release_merge push "$base" "$head" "$rebase" "$head $tree"; then
    echo '错误地接受了单亲预合并、错误来源或过期归档。' >&2
    exit 1
  fi

  git read-tree --reset -u "$base"
  add_files changes/second.md
  main=$(git rev-parse HEAD)
  synced_tree=$(git -c merge.directoryRenames=false merge-tree --write-tree "$head" "$main")
  sync=$(git commit-tree "$synced_tree" -p "$head" -p "$main" -m '同步主线')
  can_refresh_release "$head" "$main" "$email"
  can_refresh_release "$sync" "$main" "$email"
  git read-tree --reset -u "$sync"
  printf '手工修改\\n' >> changelog/0.2.35/first.md
  git add changelog
  changed=$(git write-tree)
  manual=$(git commit-tree "$changed" -p "$sync" -m '保留人工修改')
  mixed=$(git commit-tree "$changed" -p "$head" -p "$main" -m '同步时修改')
  forged=$(git -c user.email="$email" commit-tree "$changed" -p "$base" -m 'chore(release): 发布 v0.2.35')
  if can_refresh_release "$manual" "$main" "$email" ||
     can_refresh_release "$mixed" "$main" "$email" ||
     can_refresh_release "$forged" "$main" "$email" ||
     can_refresh_release "$sync" "$base" "$email" ||
     verify_release_merge push "$base" "$head" "$forged" "$snapshot"; then
    echo '不得覆盖人工改动、引入主线外的提交或发布不一致的树。' >&2
    exit 1
  fi
)

# 提交仍存在但树不可读时，不能按空差异跳过检查。
tree=$(git rev-parse 'HEAD^{tree}')
mv -- ".git/objects/${tree:0:2}/${tree:2}" "$sandbox/损坏的树"
expect_plan '差异生成失败' HEAD^ HEAD "${jobs[@]}"

valid='{
  "rules": {"result":"success","outputs":{"go":"true","web":"true","cover":"false","image":"false","vulnerabilities":"true","extra":"ignored"}},
  "go": {"result":"success","outputs":{}},
  "web": {"result":"success"},
  "cover": {"result":"skipped"},
  "image": {"result":"skipped"},
  "vulnerabilities": {"result":"success"},
  "unrelated": {"result":"failure"}
}'

adjust_needs() {
  jq -c "$1" <<< "$valid"
}

expect_rejected() {
  local label=$1 diagnostic=$2 needs=$3 actual
  if actual=$(NEEDS=$needs "$gate" 2>&1); then
    printf '%s：门禁错误地放行了检查结果\n' "$label" >&2
    exit 1
  fi
  if [[ $actual != *"$diagnostic"* ]]; then
    printf '%s：预期报错包含 %s，实际为 %s\n' "$label" "$diagnostic" "$actual" >&2
    exit 1
  fi
}

reject_change() {
  local needs
  needs=$(adjust_needs "$3")
  expect_rejected "$1" "$2" "$needs"
}

NEEDS=$valid "$gate"
NEEDS=$(adjust_needs '.rules.outputs |= map_values("false") | (.go,.web,.cover,.image,.vulnerabilities).result = "skipped"') "$gate"
NEEDS=$(adjust_needs '.rules.outputs |= map_values("true") | (.go,.web,.cover,.image,.vulnerabilities).result = "success"') "$gate"
expect_rejected '空输入' NEEDS ''
expect_rejected '非法 JSON' NEEDS '{'
expect_rejected '多个 JSON 对象' NEEDS "{} $valid"
expect_rejected '输入不是对象' NEEDS '[]'
reject_change '缺少 rules' 'rules：' 'del(.rules)'
reject_change 'rules 失败' 'rules：' '.rules.result = "failure"'
reject_change 'rules 取消' 'rules：' '.rules.result = "cancelled"'
reject_change 'rules 跳过' 'rules：' '.rules.result = "skipped"'
reject_change '缺少计划对象' 'rules.outputs：' 'del(.rules.outputs)'
reject_change '计划字段不是字符串' 'rules.outputs.go：' '.rules.outputs.go = true'
reject_change '计划字段不是布尔字符串' 'rules.outputs.web：' '.rules.outputs.web = "True"'
reject_change '计划字段为空' 'rules.outputs.cover：' '.rules.outputs.cover = ""'
reject_change '应运行却跳过' 'go：预期 success，实际 "skipped"' '.go.result = "skipped"'
reject_change '应运行但失败' 'web：预期 success，实际 "failure"' '.web.result = "failure"'
reject_change '应运行但取消' 'vulnerabilities：预期 success，实际 "cancelled"' '.vulnerabilities.result = "cancelled"'
reject_change '应跳过却成功' 'cover：预期 skipped，实际 "success"' '.cover.result = "success"'
reject_change '应跳过却取消' 'image：预期 skipped，实际 "cancelled"' '.image.result = "cancelled"'
reject_change '不认识的结果' 'go：预期 success，实际 "pending"' '.go.result = "pending"'
for job in "${jobs[@]}"; do
  reject_change "缺少 $job 的计划" "rules.outputs.${job}：" "del(.rules.outputs.$job)"
  reject_change "缺少 $job 的结果" "${job}：" "del(.$job.result)"
done

printf 'CI 检查计划与门禁测试通过。\n'
