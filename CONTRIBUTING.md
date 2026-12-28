# 参与开发

目录职责、边界和代码约定见 [AGENTS.md](AGENTS.md)，动手前先读它。

## 准备

需要 Go 1.26.12+、Node.js 22.18+ 和 pnpm。

```bash
make deps build  # 同时装好 git 钩子
make ci          # 完整检查，提交前运行
make check-workflows  # 改了工作流或发布脚本时运行，需要 ShellCheck 和 jq
make cover-test  # 改了翻唱服务时运行，需要 Python 3.12+
```

## 提交与合并

1. 从 `main` 拉出分支，改完后提 PR 回 `main`。依赖另一个 PR 时可以先以它的分支为目标；底层合并后再对 `main` 同步、检查和合并。
2. 按[提交约定](#提交约定)拆分和书写提交，PR 标题用同样的格式。
3. 主程序每项用户可见的改动用 `make changelog` 新建一个文件，跟改动一起提交。分类、写法和例子见[莫芙的更新日志](CHANGELOG.md)。
4. 与 `main` 同步，`CI OK` 通过、评审意见都已解决后合并。

### 提交约定

标题用中文 [Conventional Commits](https://www.conventionalcommits.org/zh-hans/)：`<type>(<scope>): <说明>`，例如 `fix(llm): 断线时自动重连`。`make deps` 装的钩子会在提交时检查，CI 用同一份规则检查 PR 的标题和每一笔提交，规则在 [scripts/check-commits.sh](scripts/check-commits.sh)。

- `type` 取 `feat`、`fix`、`perf`、`refactor`、`docs`、`test`、`build`、`ci`、`chore`、`revert`；`scope` 写最小的改动单元，例如 `web/admin`、`assistant`、`site`。
- 说明必须有中文，宜在 50 字内，直接说做了什么，不用 `+` 或 `、` 把几件事堆在一起；需要堆的时候就该拆成几笔。
- 正文和标题之间空一行，用“- ”开头的列表写改动的事实，为什么这样做写在 PR 里。只有标题就够时不写正文。
- 一笔提交只解决一个问题，带上它的测试、文档和更新日志。每一笔都能单独构建和回退。
- 公共能力先提交，用到它的地方后提交。无关的修复和格式化另开一笔。
- 一个 PR 对应一次改动时，选 **Squash and merge**，默认用 PR 标题。要保留逐笔提交和分支历史时选 **Create a merge commit**；要逐笔保留改动、保持主线线性时选 **Rebase and merge**，提交哈希会改变。

### CI 检查什么

每个 PR 和 `main` 上的推送都会检查仓库规则。其余任务按[变更路径](scripts/ci-plan.sh)选择：改聊天窗口也要测内嵌它的 Go 服务，改官网页面不用构建主镜像，改翻唱服务可以单独测。移动文件同时看新旧位置，共享输入或未知路径按全量检查。`CI OK` 对照计划逐项核对；只有明确不需要的任务才能跳过。

| 任务 | 内容 |
| --- | --- |
| Check repository rules | 仓库边界、工作流、更新文件和版本递增、检查计划、提交说明和 PR 标题。改完 PR 标题后重跑这个任务 |
| Go and SDK | Go 测试与静态检查，用 TypeScript SDK 连一次真正的服务，本地是 `make test-go test-sdk lint-go` |
| Web and site | 全部 TypeScript 的类型与格式检查，后台和官网的测试，本地是 `make lint-web test-web` |
| Test the cover service | 翻唱服务的测试；改动 `cover/` 的 PR 还会试建镜像，离线检查模型加载接口 |
| Build the image | 核对镜像内的版本和构建提交，启动服务并检查健康状态；PR 在临时本地仓库演练两个平台的推送和索引校验 |
| Scan dependencies | 检查 Go 和整个 pnpm 工作区（包括官网构建依赖），发现依赖漏洞时提醒；扫描工具运行出错会拦截合并 |

## 官网

`main` 有相关改动时，会构建 `site/` 并发布成镜像 `ghcr.io/vod-studio/mofubot-site:latest`。待发条目不显示在官网。归档后的新版本必须已正式发布才允许上线；主程序发版成功后会自动触发一次官网更新。镜像里只有静态页面和 nginx，监听 80 端口，绑定什么域名都不用重新构建。在自己的服务器上直接运行时，由前面的反向代理提供 HTTPS：

```bash
docker run -d --name mofubot-site --restart always --pull always -p 8080:80 ghcr.io/vod-studio/mofubot-site:latest
```

也可以让 `main` 更新时自动部署：把服务器登记成带 `rua` 标签的 GitHub runner，前面用 nginx-proxy 转发和申请证书，再设置域名。运行方式见 [site/compose.yml](site/compose.yml)。

```bash
gh variable set SITE_DOMAIN --body <域名>
gh variable set SITE_PROXY --body <代理地址>  # 服务器要走代理才能访问 GitHub 时设置
gh workflow run site.yml --ref main
```

将 `site` 环境的部署分支限制为 `main`。组织的 Actions → Runner groups 只允许本仓库受保护分支的官网工作流使用该 runner。PR 只验证构建，不能推送镜像或使用部署任务。

部署拉取本次推送的 `@sha256:…`，不重新解析 `latest`。切换后核对容器镜像、首页和文档；失败时有健康旧镜像就回滚。`main` 上已有更新的官网改动时，旧任务不会再部署。

## 发版

### 先合并功能，再决定何时发布

主程序的 `feat`、`fix`、`perf`、`revert` 要用 `make changelog NAME=英文短名` 在 `changes/` 新增更新说明，跟改动一起提交。不同 PR 不用协调版本号。已合并的纸条不能覆盖，历史归档不能改写。仅改文档、CI、官网或翻唱服务不用建文件。

1. 普通 PR 进入 `main` 后不发主程序，不更新 `latest`。有待发条目时，主线 `CI OK` 通过后机器人创建或刷新同一个 `release/mofubot` → `main` 的发布 PR。不要直接往发布分支提交，也不用点 **Update branch**。误点后，最新 `main` 的 **Update the release PR** 会识别纯同步提交并重新汇总；如有人工改动则停止，不会覆盖。
2. 要发版时检查版本、条目和升级提醒，确认文件变更只有整批更新说明的移动。若 GitHub 提示工作流待批准，点击 **Approve and run workflows**，等最新提交的 **CI OK** 通过，建议选 **Squash and merge**，在主线上只留一笔归档提交。批准运行检查不等于批准合并；机器人不会代为批准或合并。平时可以继续合入功能，不必逐次批准中间批次。
3. 只有合并这个 PR 才会发布主程序。它必须直接基于最新 `main`，且只把基线上的全部纸条原样移到一个 `changelog/<版本>/` 目录。目标分支前进后需重新汇总，不能用普通分支手动归档代替。

默认从上个归档升一个补丁号。例如上版 `0.2.34`，三个功能 PR 可以一起发布成 `0.2.35`。明确要求升次版本才用 `make changelog NAME=英文短名 BUMP=minor`；主版本须由项目负责人决定，使用 `BUMP=major`。非默认升级标记作用于整个批次，不能混用。提交标题带 `!` 的不兼容变更须在本次 PR 中明确选择升级方式，另写「升级提醒」说明用户该怎么做。

`./scripts/release-notes.sh --check origin/main` 用于本地复核，堆叠 PR 换成实际目标分支。普通变更无输出，只有完整归档才输出版本号。汇总任务失败时重跑最新 `main` 的失败任务。发布 PR 更新后，检查要以最新提交为准；需要补跑时，在 PR 的 Checks 中重跑原来的 CI，不能用独立派发的检查代替。

### 合并与补发

发布 PR 合并后，`main` 的 `CI OK` 通过才执行排队发布，不用手动打标签：

1. 只取本次 CI 验证过的 `linux/amd64` 与 `linux/arm64` 镜像，推送并合并为多架构索引 `ghcr.io/vod-studio/mofubot:<版本>`，逐平台对照远端摘要和镜像 ID。
2. 创建指向该提交的 `v<版本>` 标签和 GitHub Release 草稿，核对版本和多架构索引摘要后公开。
3. 只有当前最高版本才能更新 `latest`，同系列最高补丁才能更新次版本浮动标签（如 `0.2`，1.0 之后同步主版本标签）。补发旧版不会让使用浮动标签的部署退回去。

中断时在**原来的运行**里重跑失败的任务，复用已验证的镜像（保留 14 天）。如果既有标签指向别的提交或同版本镜像摘要冲突，停止发布并核对来源，不移动标签、不覆盖镜像。已经交付的内容有误时发下一个补丁版本。

翻唱服务 `ghcr.io/vod-studio/mofubot-cover` 不跟主程序版本。`cover/` 的内容改变时按目录树标识复用或构建镜像，只有当前 `main` 上的那棵树能更新它的 `latest`。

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
| `main` | [是](.github/rulesets/main.json) | 不能删除或强制推送；只能通过 PR 合并；分支须与 `main` 同步且 `CI OK` 通过；评审对话必须全部解决 |
| `v*` 标签 | [是](.github/rulesets/release-tags.json) | 不能删除或移动，保证版本对应的源码不变 |
| 其他分支 | 否 | 临时的工作分支，允许强制推送，合并后自动删除 |

- 两条规则都没有例外名单，管理员也要遵守。
- 必选检查只有 `CI OK`。新增检查时同时更新 `ci.yml` 的 `ci-ok.needs`、[计划](scripts/ci-plan.sh)、[门禁](scripts/ci-gate.sh)和[门禁测试](scripts/test-ci-plan.sh)，不用改远端规则。
- 不要求批准人数，否则只有一位维护者在线时无法合并。需要时把 `required_approving_review_count` 改为 `1`；要求由 [CODEOWNERS](.github/CODEOWNERS) 批准时，再把 `require_code_owner_review` 改为 `true`。

### 其他设置

| 位置 | 设置 |
| --- | --- |
| General | 默认分支为 `main`；允许合并提交、压缩、变基；压缩时默认用 PR 标题，正文留空；合并后自动删除分支 |
| Actions → General | 工作流默认只读，允许 GitHub Actions 创建和批准 PR（GitHub 合并为一个开关）。只有受保护主线的汇总任务需要写 PR，不自动批准或合并。外部贡献者的工作流要先批准 |
| Advanced Security | 打开代码扫描、漏洞私密报告、Dependabot 告警、密钥扫描与推送拦截 |
| 组织的 Packages → `mofubot`、`mofubot-cover` → Package settings | 只能手动设置：Manage Actions access 里加入本仓库，权限选 Write，否则发版时推送镜像会被拒绝 |
| 组织的 Packages → `mofubot-site` → Package settings | 第一次发布后手动改为 Public，否则服务器拉不到官网镜像 |
