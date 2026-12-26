#!/bin/bash
# 检查一段提交的标题是否符合 CONTRIBUTING.md 的约定。用法：check-commits.sh <起点>..<终点>
set -euo pipefail
export LC_ALL=C.UTF-8
failed=0
while IFS=$'\t' read -r commit author title; do
	[[ $author == *"[bot]"* ]] && continue
	why=
	if ! [[ $title =~ ^(feat|fix|perf|refactor|docs|test|build|ci|chore|revert)(\([a-z0-9/._-]+\))?!?:\ [^\ ] ]]; then
		why="格式应为 <type>(<scope>): <说明>"
	elif ! printf '%s' "$title" | grep -qP '\p{Han}'; then
		why="说明要写中文"
	elif ((${#title} > 72)); then
		why="标题太长，说清一件事就够了，细节写进正文"
	fi
	if [[ $why ]]; then
		echo "$commit $title"
		echo "    $why"
		failed=1
	fi
done < <(git log --no-merges --format='%h%x09%an%x09%s' "$1")
exit $failed
