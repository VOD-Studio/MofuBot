#!/usr/bin/env bash
set -euo pipefail

fail() {
  printf '%s\n' "$*" >&2
  exit 1
}

branch=release/mofubot
api=repos/$GITHUB_REPOSITORY
case $GITHUB_EVENT_NAME in
  pull_request) base=$(jq -er '.pull_request.base.sha' "$GITHUB_EVENT_PATH") ;;
  push) base=$(jq -er '.before' "$GITHUB_EVENT_PATH") ;;
  workflow_dispatch)
    [[ $GITHUB_REF == refs/heads/$branch ]] || fail '只能为发布分支手动派发 CI'
    base=$(git rev-parse refs/remotes/origin/main)
    ;;
  *) fail '未知的检查来源' ;;
esac

# PR 使用 GitHub 合并结果和实际目标分支比较；堆叠 PR 不重复计算下层分支的更新。
release=$(./scripts/release-notes.sh --check "$base")
version=$(./scripts/release-notes.sh --version)
if [[ -n $release ]]; then
  # 目录一致只是必要条件。发布提交必须来自同仓机器人的唯一 PR，且直接基于本次 main。
  case $GITHUB_EVENT_NAME in
    pull_request) pulls=$(jq -c '[.pull_request]' "$GITHUB_EVENT_PATH") ;;
    workflow_dispatch)
      pulls=$(gh api -X GET "$api/pulls" -f state=open -f base=main -f "head=$GITHUB_REPOSITORY_OWNER:$branch")
      ;;
    push)
      pulls=$(gh api "$api/commits/$GITHUB_SHA/pulls" | jq -c --arg sha "$GITHUB_SHA" \
        '[.[] | select(.merged_at != null and .merge_commit_sha == $sha)]')
      ;;
  esac
  head=$(jq -er --arg repo "$GITHUB_REPOSITORY" --arg branch "$branch" '
    [.[] | select(.user.login == "github-actions[bot]" and .base.ref == "main"
      and .head.repo.full_name == $repo and .head.ref == $branch)]
    | select(length == 1) | .[0].head.sha | select(test("^[a-f0-9]{40}$"))
  ' <<< "$pulls") || fail '只有机器人创建的 release/mofubot → main PR 可以归档版本'
  [[ $(git show -s --format=%P "$head") == "$base" ]] || fail '发布 PR 已过期，请等待机器人重新汇总'
  if [[ $GITHUB_EVENT_NAME == workflow_dispatch ]]; then
    [[ $GITHUB_SHA == "$head" ]] || fail '派发的提交已不是发布 PR 的最新提交'
  else
    [[ $(git show -s --format=%P HEAD) == "$base $head" ]] || fail '合并提交与发布 PR 不符'
  fi
  [[ $(git rev-parse 'HEAD^{tree}') == "$(git rev-parse "$head^{tree}")" ]] || fail '合并结果与发布内容不一致'
elif [[ $GITHUB_EVENT_NAME == workflow_dispatch || ${GITHUB_HEAD_REF:-} == "$branch" ]]; then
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
