#!/bin/sh
# MofuBot 面向任何网站：仓库里不出现具体网站的专用引用，也不依赖仓库之外的本地代码。
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)

# 名称拆开写，避免本脚本命中自己。CODEOWNERS 里是维护者的账号，不算引用网站。
# 官网自己的地址也不算，先去掉再找，同一行里的其他引用照样会查出来。
banned="vio""let|xun""rua"
own="https://mofubot\.xun""rua\.top"
if git -C "$root" grep -nIiE --untracked "$banned" -- . ':!.github/CODEOWNERS' | sed -E "s#$own##g" | grep -iE "$banned"; then
	echo "不能引用具体网站，请改用接入协议描述" >&2
	exit 1
fi
if git -C "$root" grep -nE --untracked '^replace ' -- '*.mod'; then
	echo "不能用 replace 依赖仓库之外的代码" >&2
	exit 1
fi
