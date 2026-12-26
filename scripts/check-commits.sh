#!/bin/bash
# 检查提交说明是否符合 CONTRIBUTING.md 的约定，本地钩子和 CI 共用。用法：
#   check-commits.sh <起点>..<终点>    一段提交
#   check-commits.sh --message <文件>  正在写的提交说明
#   check-commits.sh --title <标题>    PR 标题
set -euo pipefail
export LC_ALL=C.UTF-8
failed=0

# check <名称> <说明全文>
check() {
	local name=$1 title body why=
	title=${2%%$'\n'*}
	if ! [[ $title =~ ^(feat|fix|perf|refactor|docs|test|build|ci|chore|revert)(\([a-z0-9/._-]+\))?!?:\ [^\ ] ]]; then
		why="格式应为 <type>(<scope>): <说明>"
	elif ! grep -qP '\p{Han}' <<< "$title"; then
		why="说明要写中文"
	elif ((${#title} > 72)); then
		why="标题太长，说清一件事就够了，细节写进正文"
	elif [[ $title == *" + "* ]]; then
		why="标题用 + 堆了几件事，应该拆成几笔提交"
	elif [[ $2 == *$'\n'* ]]; then
		body=${2#*$'\n'}
		if [[ $body != $'\n'* ]]; then
			why="标题和正文之间要空一行"
		# 列表项、它的续行，以及 Co-Authored-By 这类附注
		elif body=$(printf '%s' "$body" | grep -vE '^$|^- |^  +[^ ]|^[A-Z][A-Za-z-]+: |^BREAKING CHANGE: '); then
			why="正文用“- ”开头的列表写改动的事实：${body%%$'\n'*}"
		fi
	fi
	[[ $why ]] || return 0
	echo "$name $title"
	echo "    $why"
	failed=1
}

case ${1:-} in
--message)
	message=$(sed '/^# -* >8 -*$/,$d' "$2" | git stripspace --strip-comments)
	# 合并提交，以及稍后会并进别的提交的那些
	[[ $message =~ ^(Merge|fixup!|squash!|amend!)\  ]] || check 提交说明 "$message"
	;;
--title) check "PR 标题" "$2" ;;
*)
	while read -r commit; do
		[[ $(git log -1 --format=%an "$commit") == *"[bot]" ]] && continue
		check "$commit" "$(git log -1 --format=%B "$commit")"
	done < <(git log --no-merges --format=%h "$1")
	;;
esac
exit $failed
