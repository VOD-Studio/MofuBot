.PHONY: help deps hooks changelog web site screens build test test-go test-sdk test-web cover-test lint lint-go lint-web boundaries check-workflows ci run example

help: ## 显示帮助
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "%-12s %s\n", $$1, $$2}'

deps: hooks ## 安装前端依赖和 git 钩子
	pnpm install --frozen-lockfile

# 已经自己设过钩子目录时不改动；不在 git 仓库里时跳过
hooks: ## 安装 git 钩子，提交时检查格式和提交说明
	@git rev-parse --git-dir >/dev/null 2>&1 || exit 0; git config core.hooksPath >/dev/null || git config core.hooksPath scripts/hooks

BASE ?= origin/main
changelog: ## 新建一条更新说明，默认升补丁号；可传 NAME、KIND、TEXT、BUMP
	@./scripts/release-notes.sh --new "$(BASE)"

web: ## 构建聊天窗口与后台页面
	pnpm --filter @mofubot/web build

export ASTRO_TELEMETRY_DISABLED = 1

site: web ## 构建官网到 site/dist
	pnpm --filter @mofubot/site build

# 样例里有一个独立前端，先构建到它的 web/pad
screens: web ## 打包插件界面的样例到 bin/screens.zip
	cd web && pnpm exec vite build ../examples/plugin-screens/pad --config /dev/null --base ./ --outDir ../web/pad --emptyOutDir --target es2022
	rm -rf bin/screens bin/screens.zip && mkdir -p bin/screens
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/screens/plugin ./examples/plugin-screens
	cp -r examples/plugin-screens/plugin.json examples/plugin-screens/web bin/screens/
	cd bin/screens && zip -qr ../screens.zip .

build: web ## 构建服务到 bin/mofubot
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.build=$$BUILD" -o bin/mofubot ./cmd/mofubot

test: test-go test-sdk test-web ## 运行 Go 与 TypeScript 测试

test-go: build
	go test ./...

# TypeScript SDK 的测试会启动真正的服务
test-sdk: build
	pnpm --filter ./sdk/typescript test

test-web: web
	pnpm --filter @mofubot/web --filter ./site test

cover-test: ## 测试翻唱服务，需要 Python 3.12+，依赖装在 bin/ 下
	test -d bin/cover-venv || python3 -m venv bin/cover-venv
	bin/cover-venv/bin/pip install -q $$(grep -E '^(numpy|scipy|soundfile|soxr)=' cover/requirements.txt)
	bin/cover-venv/bin/python -m unittest discover -s cover/tests -t .

lint: lint-go lint-web ## 静态检查

lint-go:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	@if command -v golangci-lint >/dev/null; then golangci-lint run; else go vet ./...; fi

lint-web:
	pnpm check

boundaries: ## 检查没有引用具体网站或仓库之外的代码
	./scripts/check-boundaries.sh

# rhysd/actionlint 1.7.12 不识别 GitHub Actions 的 concurrency.queue。
check-workflows: ## 校验工作流、交付脚本和 CI 门禁，需要 ShellCheck 和 jq
	go run actionlint.kjanat.dev/cmd/actionlint@v1.17.1
	shellcheck -x scripts/ci-*.sh scripts/test-ci-plan.sh scripts/publish-*.sh scripts/deploy-site.sh scripts/release-notes.sh
	./scripts/test-ci-plan.sh

ci: boundaries deps lint test ## 完整检查

run: build ## 本地启动服务
	./bin/mofubot serve

example: ## 启动示例网站，需要 MOFUBOT_SITE_KEY
	go run ./examples/plant-shop
