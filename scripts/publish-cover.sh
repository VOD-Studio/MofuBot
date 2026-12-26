#!/usr/bin/env bash
set -euo pipefail
# shellcheck source=scripts/publish-registry.sh
source "$(dirname "$0")/publish-registry.sh"

tree=$(git rev-parse HEAD:cover)
tag=tree-$tree
publish_init

case $1 in
	check)
		published=false
		if registry_manifest "$tag" "$state/tree.json"; then
			published=true
		fi
		printf 'tree=%s\npublished=%s\n' "$tree" "$published" >> "$GITHUB_OUTPUT"
		;;
	promote)
		registry_manifest "$tag" "$state/tree.json" || publish_error "$IMAGE:$tag 不存在"
		digest=$manifest_digest
		type=$manifest_type
		[[ -z ${EXPECTED_DIGEST:-} || $digest == "$EXPECTED_DIGEST" ]] || publish_error "$IMAGE:$tag 与构建摘要不符"
		if registry_manifest latest "$state/latest.json" && [[ $manifest_digest == "$digest" ]]; then
			exit 0
		fi
		# 工作流排队不等于按提交顺序执行。只提升 main 当前的 cover 树，允许其后的无关提交。
		main_tree=$(gh api "repos/$GITHUB_REPOSITORY/git/trees/main" | jq -er '
			select(.truncated == false) | .tree[] | select(.path == "cover" and .type == "tree") | .sha
		')
		if [[ $tree == "$main_tree" ]]; then
			registry_set_tag latest "$state/tree.json" "$type" "$digest"
		else
			printf 'main 的 cover 已更新，保留 %s:%s，不更新 latest。\n' "$IMAGE" "$tag"
		fi
		;;
	*) publish_error '用法：publish-cover.sh check|promote' ;;
esac
