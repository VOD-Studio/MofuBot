# 参与开发

目录职责、边界和代码约定见 [AGENTS.md](AGENTS.md)，动手前先读它。

## 准备

需要 Go 1.26.10+、Node.js 22.18+ 和 pnpm。

```bash
make deps build
make ci          # 完整检查，提交前运行
make cover-test  # 改了翻唱服务时运行，需要 Python 3.12+
```

## 提交与合并

1. 从 `main` 拉出分支，改完后提 PR 回 `main`。
2. 提交信息和 PR 标题用 [Conventional Commits](https://www.conventionalcommits.org/zh-hans/)，说明写中文，例如 `fix(llm): 断线时自动重连`。
3. 使用者能感受到的变化写进 [CHANGELOG.md](CHANGELOG.md) 最上面的版本。那个版本已经发布时，在上面新开一个。
4. `CI OK` 通过、评审意见都已解决后合并。

## 发版

版本号以 `CHANGELOG.md` 最上面的版本为准，不用手动打标签。

`main` 上的检查通过后，如果这个版本还没有对应的 `v*` 标签，会自动：

1. 构建并推送 `ghcr.io/vod-studio/mofubot:<版本>`，它是最高版本时同时更新 `latest`；
2. 创建标签和 GitHub Release，内容取自更新日志，并附上镜像摘要。

只改文档或 CI 的合并不会发布新版本。中途失败时在 Actions 里重跑失败的任务。已经发布的版本不能修改，有问题就发下一个补丁版本。

翻唱服务的镜像 `ghcr.io/vod-studio/mofubot-cover` 不跟版本号，`cover/` 有变化时才更新。

## 仓库设置

### 分支与标签保护

规则保存在 [.github/rulesets/](.github/rulesets)，改规则时先改文件，再由管理员应用。

| 规则 | 作用范围 | 内容 |
| --- | --- | --- |
| [Protect main](.github/rulesets/main.json) | 默认分支 | 不能删除或强制推送；只能通过 PR 合并；`CI OK` 必须通过；评审对话必须全部解决 |
| [Protect release tags](.github/rulesets/release-tags.json) | `v*` 标签 | 不能删除或移动，保证版本对应的源码不变 |

- 两条规则都没有例外名单，管理员也要遵守。
- 必选检查只有 `CI OK`，它汇总了其余检查。新增检查时加进 `ci.yml` 里 `ci-ok` 的 `needs`，不用改规则。
- 不要求批准人数，否则只有一位维护者在线时无法合并。需要时把 `required_approving_review_count` 改为 `1`；要求由 [CODEOWNERS](.github/CODEOWNERS) 批准时，再把 `require_code_owner_review` 改为 `true`。

首次应用可以在 Settings → Rules → Rulesets → New ruleset → Import a ruleset 里导入文件，也可以用命令行：

```bash
gh api -X POST repos/VOD-Studio/MofuBot/rulesets --input .github/rulesets/main.json
gh api -X POST repos/VOD-Studio/MofuBot/rulesets --input .github/rulesets/release-tags.json
```

规则已经存在时，先用 `gh api repos/VOD-Studio/MofuBot/rulesets` 查到编号，再把命令改成 `-X PUT` 和 `rulesets/<编号>`，否则会多出一条同名规则。

### 其他设置

| 位置 | 设置 |
| --- | --- |
| General | 默认分支为 `main`；打开 Automatically delete head branches |
| Actions → General | Workflow permissions 选 Read repository contents；需要写权限的任务在工作流里单独声明 |
| Advanced Security | 打开 Private vulnerability reporting、Dependabot alerts、Secret scanning 与 Push protection |
| 组织的 Packages → `mofubot`、`mofubot-cover` → Package settings | Manage Actions access 里加入本仓库，权限选 Write，否则发版时推送镜像会被拒绝 |
