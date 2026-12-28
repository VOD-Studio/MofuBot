# MofuBot

通用的网站智能助手，任何网站都能接入。

## 边界

- 网站主动连接 MofuBot。MofuBot 不访问网站，也不出现任何具体网站的名称、数据模型或专用判断。
- 不用 `replace` 引用仓库之外的代码。`make boundaries` 会检查以上两点。
- 权限由网站在执行时校验，用户确认由页面直接提交给网站。MofuBot 不能伪造用户身份，也不能代替用户确认。
- 推送的内容视为对所有人公开。只对部分用户可见的数据只能通过登记的功能查询。
- 参考其他聊天机器人的功能时独立实现，不复制 GPL 或 AGPL 项目的代码、提示词和素材。

## 目录

| 目录 | 职责 |
| --- | --- |
| `protocol/` | 协议类型与正文，只依赖标准库。改协议时同步 Go、TypeScript 两个 SDK |
| `sdk/` | 供网站使用的 SDK；`sdk/plugin/` 供插件使用，改插件协议时同步其 README，改界面的类型后用 `go test ./sdk/plugin/ui -update` 重新生成 TypeScript 的类型 |
| `internal/plugin/` | 安装与运行插件，通过 `Extension` 接入对话。插件的数据由 `internal/pluginstore/` 保存，数据归谁由正在处理的调用决定，不听插件说的 |
| `conformance/` | 检查网站是否符合协议，`mofubot check` 使用它 |
| `internal/` | 服务端实现，由 `internal/app` 装配 |
| `internal/llm/` | 模型接口与各家协议。其他包只使用统一类型，不判断厂商 |
| `internal/assistant/` | 一轮对话的流程。新能力通过 `Extension` 接入 |
| `cover/` | 翻唱服务，用 Python 写的独立容器，只通过 HTTP 与 MofuBot 往来。镜像里的 Seed-VC 是 GPL-3.0，只在构建时下载，不放进仓库。改动后运行 `make cover-test` |
| `docs/` | 使用说明，README 只放简介和快速开始，`README.md`（英文）与 `README.zh-CN.md` 一起改。功能变化时同步对应文档 |
| `web/` | 聊天窗口与后台页面，构建产物内嵌进二进制。窗口用 Preact 以保持小体积，后台用 React 和 shadcn/ui。目录按 [FSD](#前端分层) 划分 |
| `site/` | 官网，用 Astro 构建成纯静态页面，部署时不需要服务。文档、更新日志、自带的机器人和插件都在构建时读仓库里的原文件，不要另抄一份；新增文档时加进 `src/lib/docs.ts` 的目录。演示对话都是写好的，不能让人以为连着模型。站内地址一律用 `url()`，不带 `.html`，部署在子路径下才不会断。首页和插件页用 `layouts/Story.astro` 和 `story.css`，其余页面用 `layouts/Base.astro` 和 `site.css`，两套样式互不加载，只有页脚共用 `components/Footer.astro`。首页的一幕是 `src/scenes` 里的一个文件，功能页的一项是 `src/features` 里的一个文件，文件名开头的数字决定先后。官方插件构建时从插件目录下载，连不上时本地只列自带的，CI 里会构建失败；`src/lib/plugin-notes.ts` 给认识的插件补图标、分类和命令，没写到的照样列出。换页不重新加载，页面脚本从 `onPage` 开始。大图放 `src/img`，用 `Pic` 显示，构建时会压成几种宽度；标题字体只保留页面用到的字。看板娘莫芙就是默认的机器人 Mofu，形象和性格要两边一致。用 `make site` 构建 |
| `examples/plant-shop/` | 示例网站，每次协议变化都要用它验证 |
| `examples/plugin-toolbox/` | 示例插件，随镜像提供 |
| `examples/plugin-screens/` | 插件界面的样例，每种组件和位置都用到，不随镜像提供。加了组件要在这里用一次，并在浏览器里看过 |

## 前端分层

`web/src/admin/`、`web/src/widget/` 与 `web/src/portal/` 是三个独立的应用，各自按 Feature-Sliced Design 分层，只能引用下面的层，同一层的业务块互不引用，`test/layers.test.ts` 会检查。都用的放在 `web/src/common/`。

- `portal/` 是用户打开插件应用的网页（`/app/`），和后台一起构建，可以引用 `admin/shared/`，不能引用后台的其他层。
- `web/src/kit/` 是随插件的独立前端提供的 `mofubot/app.js` 和 `mofubot/app.css`。插件直接引用里面的类名和变量，只加不改，用法写在 `sdk/plugin/README.md`。

| 层 | 放什么 |
| --- | --- |
| `app/` | 入口、路由、整体布局、全局样式 |
| `pages/` | 一个路由一个目录。只有这一页用到的界面、类型和计算都留在这里，不提前上提 |
| `widgets/` | 能独立成块的大块界面，例如“能力”和“系统”里的每个栏目 |
| `features/` | 不止一页用到的操作，例如试聊、录入音色 |
| `entities/` | 不止一处用到的业务对象：类型、读取和展示。这一层之间可以互相引用 |
| `shared/` | 与业务无关的请求、译文、工具和控件。插件的组件树由 `shared/tree/` 显示，不能按插件的标识写专门的界面 |

业务块里再分 `ui/`、`model/`、`api/`、`lib/`。同一业务块内用相对路径，跨业务块用 `#admin/…`、`#widget/…`、`#common/…`。

## 约定

- 注释写契约、不变量和陷阱，不复述签名。
- 代码中不写死模型名称，也不按模型名称判断能力；差异放在后台的模型设置里。
- 思考内容等厂商内部状态只在同一轮工具循环内回传，不写入历史。
- 后台页面使用 `web/src/admin/shared/ui/` 里的控件和图标；其中 `base/` 是 shadcn/ui 的源码，新增组件时从上游复制再改外观。控件不加描边，用底色区分；加载和状态变化不能让周围的内容移动。界面要在手机和深色模式下都能用。界面文字直接写中文，换语言时当场生效，所以不能在模块加载时就定下来：写在对象里的会自动处理，数组和单独的常量要写成函数，否则构建报错。译文加到 `web/src/admin/shared/i18n/locales/`，服务端写给管理员看的说明和错误也在那里翻译，缺少或多余的译文会让 `pnpm test` 失败。并排的几栏用 `shared/ui/scroll.tsx` 的 `Columns` 和 `Column`，每栏各自滚动：决定“看什么”的筛选和标题放进 `pin`，操作和状态放进 `tools`，两者固定，被看的东西滚动；其他滚动区用 `Scroll`。
- 数据库迁移只追加，编号连续。
- 调用事件只投递一次，不重试，避免写操作重复执行。
- 主程序每项可感知的变化在同一笔提交里用 `make changelog NAME=英文短名` 建一个文件。先说使用者能做什么，再酌情加一句莫芙的小玩笑；升级、权限、隐私和数据风险只写事实。分类和例子见 [CHANGELOG.md](CHANGELOG.md)。
- 功能 PR 只向 `changes/` 新增纸条，不预占版本号、不改 `changelog/`。机器人把所有待发条目汇总到同一个发布 PR，由维护者决定何时合并。默认升补丁号，明确要求时才用 `BUMP=minor`，主版本由用户决定。文档、CI、官网和翻唱服务不单独触发主程序发版。流程见 [CONTRIBUTING.md](CONTRIBUTING.md#发版)。
- 提交按 [CONTRIBUTING.md](CONTRIBUTING.md#提交约定) 的约定拆分和书写：中文 `<type>(<scope>): <说明>`，一笔只做一件事。
- 提交前运行 `make ci`。
