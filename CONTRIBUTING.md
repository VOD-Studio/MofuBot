# 参与开发

目录职责、边界和代码约定见 [AGENTS.md](AGENTS.md)，动手前先读它。

## 准备

需要 Go 1.26.10+、Node.js 22.18+ 和 pnpm。

```bash
make deps build  # 同时装好 git 钩子
make ci          # 完整检查，提交前运行
make cover-test  # 改了翻唱服务时运行，需要 Python 3.12+
```

## 提交与合并

1. 从 `main` 拉出分支，改完后提 PR 回 `main`。
2. 按[提交约定](#提交约定)拆分和书写提交，PR 标题用同样的格式。
3. 使用者能感受到的变化写进 [CHANGELOG.md](CHANGELOG.md) 最上面的版本。那个版本已经发布时，在上面新开一个。
4. `CI OK` 通过、评审意见都已解决后合并。

### 提交约定

标题用中文 [Conventional Commits](https://www.conventionalcommits.org/zh-hans/)：`<type>(<scope>): <说明>`，例如 `fix(llm): 断线时自动重连`。`make deps` 装的钩子会在提交时检查，CI 用同一份规则检查 PR 的标题和每一笔提交，规则在 [scripts/check-commits.sh](scripts/check-commits.sh)。

- `type` 取 `feat`、`fix`、`perf`、`refactor`、`docs`、`test`、`build`、`ci`、`chore`、`revert`；`scope` 写最小的改动单元，例如 `web/admin`、`assistant`、`site`。
- 说明必须有中文，宜在 50 字内，直接说做了什么，不用 `+` 或 `、` 把几件事堆在一起；需要堆的时候就该拆成几笔。
- 正文和标题之间空一行，用“- ”开头的列表写改动的事实，为什么这样做写在 PR 里。只有标题就够时不写正文。
- 一笔提交只解决一个问题，带上它的测试、文档和更新日志。每一笔都能单独构建和回退。
- 公共能力先提交，用到它的地方后提交。无关的修复和格式化另开一笔。
- PR 只用合并提交，拆好的提交原样留在 `main` 上。

### CI 检查什么

| 任务 | 内容 |
| --- | --- |
| Check repository rules | 仓库边界、工作流的写法、更新日志的版本号、提交说明和 PR 标题。改完 PR 标题后重跑这个任务 |
| Go and SDK | Go 测试与静态检查，用 TypeScript SDK 连一次真正的服务，本地是 `make test-go test-sdk lint-go` |
| Web and site | 全部 TypeScript 的类型与格式检查，后台和官网的测试，本地是 `make lint-web test-web` |
| Test the cover service | 翻唱服务的测试 |
| Build the image | 构建镜像，启动后等它变为健康 |
| Scan dependencies | 依赖漏洞。只提醒，不拦合并 |

## 官网

`main` 有相关改动时，会构建 `site/` 并发布到两处：GitHub Pages，以及镜像 `ghcr.io/vod-studio/mofubot-site:latest`。镜像里只有静态页面和 nginx，监听 80 端口，绑定什么域名都不用重新构建。在自己的服务器上直接运行时，由前面的反向代理提供 HTTPS：

```bash
docker run -d --name mofubot-site --restart always --pull always -p 8080:80 ghcr.io/vod-studio/mofubot-site:latest
```

也可以让 `main` 更新时自动部署：把服务器登记成带 `rua` 标签的 GitHub runner，前面用 nginx-proxy 转发和申请证书，再设置域名。运行方式见 [site/compose.yml](site/compose.yml)。

```bash
gh variable set SITE_DOMAIN --body <域名>
gh variable set SITE_PROXY --body <代理地址>  # 服务器要走代理才能访问 GitHub 时设置
gh workflow run site.yml
```

runner 登记在组织下时，要在组织的 Actions → Runner groups 里允许这个仓库使用。

## 发版

版本号以 `CHANGELOG.md` 最上面的版本为准，不用手动打标签。

`main` 上的检查通过后，如果这个版本还没有对应的 `v*` 标签，会自动：

1. 构建并推送 `ghcr.io/vod-studio/mofubot:<版本>`，它是最高版本时同时更新 `latest`；
2. 创建标签和 GitHub Release，内容取自更新日志，并附上镜像摘要。

只改文档或 CI 的合并不会发布新版本。中途失败时在 Actions 里重跑失败的任务。已经发布的版本不能修改，有问题就发下一个补丁版本。

翻唱服务的镜像 `ghcr.io/vod-studio/mofubot-cover` 不跟版本号，`cover/` 有变化时才更新。

## 仓库设置

由管理员登录 `gh` 后运行一次，规则或设置改动后再运行一次：

```bash
./scripts/github-settings.sh
```

它会应用下面除镜像包权限以外的全部设置，可以重复运行。

### 分支与标签保护

规则保存在 [.github/rulesets/](.github/rulesets)，改规则时先改文件，合并后再运行上面的脚本。

| 对象 | 是否保护 | 规则 |
| --- | --- | --- |
| `main` | [是](.github/rulesets/main.json) | 不能删除或强制推送；只能通过 PR 用合并提交合并；`CI OK` 必须通过；评审对话必须全部解决 |
| `v*` 标签 | [是](.github/rulesets/release-tags.json) | 不能删除或移动，保证版本对应的源码不变 |
| 其他分支 | 否 | 临时的工作分支，允许强制推送，合并后自动删除 |

- 两条规则都没有例外名单，管理员也要遵守。
- 必选检查只有 `CI OK`，它汇总了其余检查。新增检查时加进 `ci.yml` 里 `ci-ok` 的 `needs`，不用改规则。
- 不要求批准人数，否则只有一位维护者在线时无法合并。需要时把 `required_approving_review_count` 改为 `1`；要求由 [CODEOWNERS](.github/CODEOWNERS) 批准时，再把 `require_code_owner_review` 改为 `true`。

### 其他设置

| 位置 | 设置 |
| --- | --- |
| General | 默认分支为 `main`；只允许合并提交；合并后自动删除分支 |
| Actions → General | 工作流默认只读，需要写权限的任务在工作流里单独声明；外部贡献者的工作流要先批准，避免 PR 里的代码在服务器上运行 |
| Advanced Security | 打开代码扫描、漏洞私密报告、Dependabot 告警、密钥扫描与推送拦截 |
| 组织的 Packages → `mofubot`、`mofubot-cover` → Package settings | 只能手动设置：Manage Actions access 里加入本仓库，权限选 Write，否则发版时推送镜像会被拒绝 |
| 组织的 Packages → `mofubot-site` → Package settings | 第一次发布后手动改为 Public，否则服务器拉不到官网镜像 |
