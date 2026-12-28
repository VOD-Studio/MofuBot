#!/usr/bin/env bash
set -euo pipefail
source ./scripts/release-git.sh

fail() {
  printf '%s\n' "$*" >&2
  exit 1
}

branch=release/mofubot
api=repos/$GITHUB_REPOSITORY
case $GITHUB_EVENT_NAME in
  pull_request)
    base=$(jq -er '.pull_request.base.sha' "$GITHUB_EVENT_PATH")
    # 重跑时也用最新标题，同时按默认压缩提交检查是否缺少更新说明。
    if [[ $(jq -r '.pull_request.user.type' "$GITHUB_EVENT_PATH") != Bot ]]; then
      number=$(jq -er '.pull_request.number' "$GITHUB_EVENT_PATH")
      SQUASH_TITLE=$(gh api "$api/pulls/$number" --jq .title)
      ./scripts/check-commits.sh --title "$SQUASH_TITLE" >&2
      export SQUASH_TITLE
    fi
    if [[ ${GITHUB_HEAD_REF:-} == "$branch" ]]; then
      tip=$(jq -er '.pull_request.head.sha' "$GITHUB_EVENT_PATH")
      [[ $(git show -s --format=%P "$tip") == "$base" ]] ||
        fail '发布分支需要重新汇总。不要点击 Update branch，请等待最新 main 的 Update the release PR，若失败请重跑该任务。'
    fi
    ;;
  push) base=$(jq -er '.before' "$GITHUB_EVENT_PATH") ;;
  *) fail '未知的检查来源' ;;
esac

# PR 使用 GitHub 合并结果和实际目标分支比较；堆叠 PR 不重复计算下层分支的更新。
release=$(./scripts/release-notes.sh --check "$base")
version=$(./scripts/release-notes.sh --version)
if [[ -n $release ]]; then
  # 目录一致只是必要条件。发布提交必须来自同仓机器人的唯一 PR，且直接基于本次 main。
  [[ $(git rev-parse HEAD) == "$GITHUB_SHA" ]] || fail '检出的提交与本次事件不符'
  if [[ $GITHUB_EVENT_NAME == pull_request ]]; then
    pulls=$(jq -c '[.pull_request]' "$GITHUB_EVENT_PATH")
  else
    pulls=$(gh api -X GET "$api/pulls" --paginate -F per_page=100 -f state=closed -f base=main \
      -f "head=${GITHUB_REPOSITORY%/*}:$branch" | jq -sc --arg sha "$GITHUB_SHA" \
      '[.[][] | select(.merged_at != null and .merge_commit_sha == $sha)]')
  fi
  head=$(jq -er --arg repo "$GITHUB_REPOSITORY" --arg branch "$branch" '
    [.[] | select(.user.login == "github-actions[bot]" and .base.ref == "main"
      and .head.repo.full_name == $repo and .head.ref == $branch)]
    | select(length == 1) | .[0].head.sha | select(test("^[a-f0-9]{40}$"))
  ' <<< "$pulls") || fail '只有机器人创建的 release/mofubot → main PR 可以归档版本'
  if [[ $GITHUB_EVENT_NAME == pull_request ]]; then
    snapshot=$(git show -s --format='%P %T' "$head")
  else
    # 压缩或变基后原提交不在主线历史中，合并后分支也可能已删除。
    snapshot=$(gh api "$api/git/commits/$head" | jq -er --arg head "$head" '
      select(.sha == $head and (.parents | length) == 1) | "\(.parents[0].sha) \(.tree.sha)"
    ') || fail '无法核实发布 PR 的原始归档提交'
  fi
  verify_release_merge "$GITHUB_EVENT_NAME" "$base" "$head" "$GITHUB_SHA" "$snapshot" ||
    fail '发布提交的基线、来源或内容与发布 PR 不符'
elif [[ ${GITHUB_HEAD_REF:-} == "$branch" ]]; then
  fail '发布分支必须归档全部待发条目，不能混入其他改动'
fi

pending=false
if [[ -d changes ]]; then pending=true; fi
cover=false
old_cover=$(git rev-parse "$base:cover")
new_cover=$(git rev-parse HEAD:cover)
if [[ $old_cover != "$new_cover" ]]; then cover=true; fi
./scripts/ci-plan.sh "$base" HEAD
printf 'version=%s\nrelease=%s\npending=%s\nrelease-cover=%s\n' "$version" "$release" "$pending" "$cover"
