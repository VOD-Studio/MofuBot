#!/usr/bin/env bash

# GitHub 检查的是双亲预合并。单笔发布 PR 经 Squash 或 Rebase 后只有主线父提交，
# 但原 PR 的父提交和文件树仍须与最终合入的基线和内容完全一致。
verify_release_merge() {
  local event=$1 base=$2 head=$3 result=$4 snapshot=$5 parents tree
  parents=$(git show -s --format=%P "$result") || return 1
  tree=$(git rev-parse "$result^{tree}") || return 1
  [[ $snapshot == "$base $tree" ]] || return 1
  [[ $parents == "$base $head" || ( $event == push && $parents == "$base" ) ]]
}

# 允许在机器人归档之上误点 Update branch。逐层重算纯合并，拒绝手工改动、
# 冲突解决和来自主线之外的提交，不能只凭作者邮箱或提交标题覆盖分支。
can_refresh_release() {
  local tip=$1 main=$2 email=$3 parent sync extra tree title archive
  while true; do
    read -r parent sync extra <<< "$(git show -s --format=%P "$tip")"
    [[ -n $parent && -z $extra ]] || return 1
    [[ -n $sync ]] || break
    git merge-base --is-ancestor "$sync" "$main" || return 1
    # GitHub 在原目录保留 main 新增的纸条，不跟随整目录改名。
    tree=$(git -c merge.directoryRenames=false merge-tree --write-tree "$parent" "$sync") || return 1
    [[ $(git rev-parse "$tip^{tree}") == "$tree" ]] || return 1
    tip=$parent
    main=$sync
  done

  git merge-base --is-ancestor "$parent" "$main" || return 1
  [[ $(git show -s --format=%ae "$tip") == "$email" ]] || return 1
  title=$(git show -s --format=%s "$tip") || return 1
  [[ $title =~ ^chore\(release\):\ 发布\ v([0-9]+\.[0-9]+\.[0-9]+)$ ]] || return 1
  archive=changelog/${BASH_REMATCH[1]}
  tree=$(git rev-parse --verify "$parent:changes") || return 1
  [[ $(git rev-parse --verify "$tip:$archive") == "$tree" ]] || return 1
  [[ -z $(git ls-tree "$tip" -- changes) && -z $(git ls-tree "$parent" -- "$archive") ]] || return 1
  git diff --quiet --no-renames --ignore-submodules=none "$parent" "$tip" -- . ':(exclude)changes' ":(exclude)$archive"
}
