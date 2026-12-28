#!/usr/bin/env bash
set -euo pipefail
source ./scripts/release-git.sh

branch=release/mofubot
repo=$GITHUB_REPOSITORY
api=repos/$repo
bot='github-actions[bot]'
email="41898282+$bot@users.noreply.github.com"

# 并发 main 可能乱序完成。旧运行只放弃更新待发布 PR，不影响已合并版本的交付。
current=$(gh api "$api/git/ref/heads/main" --jq .object.sha)
if [[ $current != "$GITHUB_SHA" ]]; then
  echo 'main 已向前推进，由新提交汇总待发条目。'
  exit 0
fi
version=$(./scripts/release-notes.sh --prepare)
if [[ -z $version ]]; then exit 0; fi
[[ $(./scripts/release-notes.sh --check HEAD) == "$version" ]] || { echo '待发条目与归档内容不一致' >&2; exit 1; }
title="chore(release): 发布 v$version"
body=$RUNNER_TEMP/release-pr.md
{
  printf '合并后发布 **v%s**。后续改动由机器人自动汇总。请勿点击 **Update branch** 或直接修改发布分支。\n\n' "$version"
  printf '准备发布时，确认只有下列更新说明被移入版本目录。若提示工作流待批准，点击 **Approve and run workflows**。等最新提交的 **CI OK** 通过，建议选择 **Squash and merge** 发布。\n\n'
  ./scripts/release-notes.sh
  previous=$(git log -1 --first-parent --format=%H "$GITHUB_SHA" -- changelog/)
  # 压缩、变基或自定义标题都不能靠提交消息还原 PR。一份 PR 可以分多次添加纸条。
  numbers=$(git log --first-parent --format=%H "$previous..$GITHUB_SHA" -- changes/ |
    while read -r sha; do
      gh api "$api/commits/$sha/pulls" --jq '.[] | select(.merged_at != null and .base.ref == "main") | .number' || exit 1
    done | sort -nu | sed 's/^/#/' | paste -sd ' ' -)
  if [[ -n $numbers ]]; then printf '\n包含的 PR：%s\n' "$numbers"; fi
  printf '\n基线：%s\n' "$GITHUB_SHA"
} > "$body"

pulls=$(gh api -X GET "$api/pulls" -f state=open -f base=main -f "head=$GITHUB_REPOSITORY_OWNER:$branch")
number=$(jq -er --arg bot "$bot" --arg repo "$repo" '
  if length == 0 then ""
  elif length == 1 and .[0].user.login == $bot and .[0].head.repo.full_name == $repo then .[0].number
  else error("发布分支已有非机器人的 PR") end
' <<< "$pulls")

# 每次从已检查的主线生成一个纯归档提交；租约避免覆盖 checkout 之后的改动。
old=$(git rev-parse --verify --quiet "refs/remotes/origin/$branch" || true)
if [[ -n $old ]] && ! can_refresh_release "$old" "$GITHUB_SHA" "$email"; then
  echo '发布分支不是机器人归档或纯主线同步，拒绝覆盖。请先核对分支上的人工改动。' >&2
  exit 1
fi
git add -A -- changes "changelog/$version"
tree=$(git write-tree)
if [[ -z $old || $(git show -s --format='%P %T' "$old") != "$GITHUB_SHA $tree" ]]; then
  commit=$(git -c user.name="$bot" -c user.email="$email" commit-tree "$tree" -p "$GITHUB_SHA" -m "$title")
  git -c 'credential.helper=!gh auth git-credential' push \
    --force-with-lease="refs/heads/$branch:$old" origin "$commit:refs/heads/$branch"
fi
if [[ -z $number ]]; then
  url=$(gh api -X POST "$api/pulls" -f base=main -f head="$branch" -f title="$title" -F "body=@$body" --jq .html_url)
else
  url=$(gh api -X PATCH "$api/pulls/$number" -f title="$title" -F "body=@$body" --jq .html_url)
fi
printf '待发布：[v%s](%s)。准备发布时请到 PR 批准运行检查，等待 CI OK 通过。\n' "$version" "$url" >> "$GITHUB_STEP_SUMMARY"
