#!/bin/sh
# 输出 CHANGELOG.md 最上面版本的说明；加 --version 只输出版本号。版本号的取法与 changelog.go 一致。
set -eu
file=$(cd "$(dirname "$0")/.." && pwd)/CHANGELOG.md
version=$(sed -n 's/^## \(.*\)（.*$/\1/p' "$file" | head -n 1)
if ! printf '%s\n' "$version" | grep -qE '^[0-9]+\.[0-9]+\.[0-9]+$'; then
	echo "CHANGELOG.md 最上面的版本应写成“## 0.1.2（2026-01-31）”" >&2
	exit 1
fi
if [ "${1:-}" = "--version" ]; then
	echo "$version"
else
	awk '/^## / { if (seen++) exit; next } seen' "$file"
fi
