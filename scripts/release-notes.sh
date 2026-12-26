#!/bin/sh
# 程序、官网和发布任务共用同一个解析器。
set -eu
cd "$(dirname "$0")/.."
exec go run ./scripts/changelog "$@"
