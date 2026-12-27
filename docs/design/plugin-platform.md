# 插件平台：审计与方案

状态：阶段 1 到 5 已实施，三个案例在做，做法以[编写插件](../../sdk/plugin/README.md)为准。审计里的源码位置对应 `0.2.20`。

## 结论

现有插件系统对“命令、工具、钩子”已经够用，进程隔离、自动重启、来源校验和换版本都可以保留。问题集中在三处：

1. **页面只有一种形状，一个位置，一种观众。** 声明一个页面就占一个后台侧栏入口，只有管理员能看，内容只能是一串卡片。
2. **宿主不知道是谁在调用它。** 插件向宿主发请求时没有带上插件标识，所以现在做不了按插件授权、计费和限流。
3. **数据与更新没有退路。** 存储要插件自己写文件，换版本不管数据格式，新版起不来时不会自动换回去。

方案把一个界面拆成四个互相独立的选择，任意组合：

| 选择 | 取值 | 谁决定 |
| --- | --- | --- |
| 在哪里 `at` | `settings`、`app`、`overview.card`、`robot.tab`、`message.menu` 等扩展点 | 插件声明，管理员可隐藏 |
| 怎么画 `view` | `page`（现有）、`tree`（组件树）、`app`（自带前端） | 插件 |
| 给谁看 `audience` | `admin`、`user`、`site`、`room` | 插件声明，宿主认证 |
| 能做什么 `permissions` | 存储、通知、定时、聊天室事件等 | 插件申请，管理员安装和升级时同意 |

没有写 `ui` 的插件就是无界面插件，不需要改任何东西。

## 一、能力审计

| 方面 | 现在有什么 | 判断 |
| --- | --- | --- |
| 进程 | 独立进程与进程组，环境变量只放行名单，崩溃后逐次加倍重启，5 次后停下 | 保留 |
| 通信 | 双向 JSON-RPC 2.0，支持取消，处理时崩溃不影响连接 | 保留 |
| 能力 | 工具、命令、三种钩子、模型来源 | 保留 |
| 谁可以用 | 按访客、登录用户、管理员、网站和聊天室限定（`assistant.Audience`） | 复用到界面 |
| 配置 | 五种单项类型，密钥加密且不回显 | 保留，复杂配置改用设置扩展 |
| 市场 | 多目录、校验和、历史版本、测试版、最低版本、自动更新 | 保留，补权限与预览 |
| 日志 | 内存里最近 200 行 | 补上落盘和结构化错误 |
| 页面 | `page/open`、`page/act`，固定的块 | 保留作 Level 1 |
| 宿主能力 | 生成文字、检索公开内容、渲染图片 | 补存储、通知、定时、事件、推送 |

## 二、限制和依据

| 限制 | 源码 |
| --- | --- |
| 协议版本必须完全相同，没有协商。加一项能力只能靠 `min_mofubot` 猜 | `internal/plugin/package.go:68` |
| 每个页面都是一个侧栏入口，最多 8 个，管理员不能隐藏或排序 | `package.go:83`，`web/src/admin/app/Layout.tsx:92`、`:116` |
| 页面请求里没有“谁在看”，接口也只对后台管理员开放 | `sdk/plugin/types.go:309`，`internal/httpapi/plugins.go:52` |
| 一个 `Section` 装下全部可选字段，次序写死，不能嵌套 | `sdk/plugin/types.go:330` |
| 图片一律裁成 150 px 的圆形头像 | `web/src/admin/pages/plugin/ui/Sections.tsx:49` |
| 只有两种布局：三列瀑布，或左侧窄卡片加右侧宽列表 | `Sections.tsx:20`、`:22` |
| 没有路由、筛选、选中和分页，插件只能记在进程变量里，不同的人会互相影响 | `sdk/plugin/types.go:309` |
| 每次操作返回整页并直接覆盖缓存，慢的旧响应会盖掉新的 | `PluginPage.tsx:62`、`:66` |
| 只能定时重新索取，最短 5 秒，不能主动推送 | `internal/plugin/page.go:21` |
| 超过 24 块或 500 行直接截掉，管理员看不到提示 | `page.go:23`、`:58` |
| 图片只能内嵌成 data URL，安装包里的图片和前端文件没有地址可用 | `sdk/plugin/types.go:334` |
| 宿主收到插件的请求时不知道是哪个插件，`site_id` 由插件自己填 | `internal/plugin/manager.go:268`、`:583`、`:603`、`:626` |
| 数据目录由插件自理。`bangumi` 为每个人写一份 JSON，`toolbox` 把所有人的备忘放在一个文件里 | `mofubot-plugins/plugins/bangumi/internal/personal/store.go`，`examples/plugin-toolbox/main.go` |
| 换版本时旧程序立即删除，新版起不来不会换回去 | `manager.go:394` |
| 换回旧版不检查数据格式 | `manager.go:383` 起的 `install` |
| 自动更新不看新版是否要了更多 | `internal/plugin/market.go:220` |
| 任何配置改动都会重启整个进程 | `manager.go:495` |
| 卸载立即删除数据，没有预告有多少 | `manager.go:579` |
| 定时任务只有宿主自己的，插件要自己开计时器，停用时靠结束进程收尾 | `internal/app/app.go:147` 起 |
| 复杂配置只能塞进文本框。`rss` 让管理员手写 JSON 数组 | `mofubot-plugins/plugins/rss/plugin.json` |

## 三、新架构

```text
                    ┌──────────────── MofuBot ────────────────┐
 后台 ──管理员会话──▶ │ 认证 → Viewer                            │
 聊天窗口 ─用户身份─▶ │   │                                     │  JSON-RPC
 个人/聊天室应用 ───▶ │ 扩展点登记 ─ 权限检查 ─ 实例与次序 ────────┼──────────▶ 插件进程
                    │   │                      │              │◀────────── 推送、存储、通知
                    │ 组件树校验            存储 / 任务 / 通知   │
                    └───┼──────────────────────────────────────┘
          宿主组件渲染（Level 1、2）   隔离的 iframe（Level 3，只能经宿主转发）
```

### 模块边界

| 位置 | 职责 | 不做什么 |
| --- | --- | --- |
| `sdk/plugin` | 协议类型和 Go 封装 | 不含界面组件 |
| `sdk/plugin/ui` | 组件树的 Go 类型、校验和限制。宿主与插件用同一份校验 | 不含样式 |
| `sdk/typescript`（`@mofubot/sdk/app`、`@mofubot/sdk/ui`） | 独立应用的桥接；组件树的类型，由 Go 的类型生成 | 不含宿主内部接口 |
| `web/src/kit` | 随独立应用的网页提供的 `mofubot/app.js` 和 `mofubot/app.css`，插件不用打包 | 不管布局 |
| `internal/plugin` | 安装、运行、权限、实例、存储、任务 | 不判断具体是哪个插件 |
| `internal/httpapi` | 把会话或身份换成 `Viewer` | 不接受请求里自报的身份 |
| `web/src/admin/shared/tree` | 组件树渲染器，后台与个人应用共用 | 不认识插件 ID |
| `web/src/portal` | 个人、网站和聊天室应用的外壳 | 不进后台 |

### 扩展点

每个扩展点固定上下文、观众和次序规则。插件只能登记到表里的位置，不能操作宿主页面。

| 扩展点 | 出现在 | 观众 | 宿主给的上下文 | 什么时候运行 |
| --- | --- | --- | --- | --- |
| `settings` | 插件详情的一栏，排在最前面 | 管理员 | 无 | 打开插件详情时 |
| `app` | 独立应用，可以深链接 | 全部四种 | 路由 | 打开时 |
| `overview.card` | 概览的小组件，管理员手动添加 | 管理员 | 尺寸 | 概览可见时 |
| `robot.tab` | 机器人编辑页的一栏 | 管理员 | 机器人编号 | 打开那一栏时 |
| `message.menu` | 聊天窗口里消息的菜单 | 用户 | 本人点的那条消息的编号和内容 | 点下时 |
| `chat.toolbar` | 聊天窗口输入框旁的按钮 | 用户 | 无 | 点下时 |

最后两个只是按钮，点了执行一次操作，可以提示一句或打开个人应用，不能自己画界面。

没有做对话记录里的消息详情和聊天室旁的面板：前者会让管理员把别人的消息交给插件，后者要网站自己腾出位置，聊天室的应用已经能满足。需要时再加，不影响现有的写法。

同一扩展点里先按管理员排的次序，再按插件名称排，插件自己不能要求排在前面。一个扩展点的内容超时或出错只影响自己，显示“重试”，不影响页面其他部分。停用插件时全部撤下。

### 导航

- 一个插件最多一个主入口。业务模块在应用内用子路由和标签组织。
- 新装的应用默认收在“插件应用”里，管理员可以固定、排序或隐藏。侧栏最多直接显示 3 个固定的，其余仍在“插件应用”里。
- `user`、`site`、`room` 的应用不出现在后台导航，入口在聊天窗口和机器人给出的链接里。

### 渲染方式

- **Level 1 `page`**：现有协议，不改。界面由宿主换成组件树显示，插件无需重写。
- **Level 2 `tree`**：插件返回组件树，宿主用自己的组件显示。插件不写样式，主题、深色、键盘和读屏由宿主负责。
- **Level 3 `app`**：安装包里带构建好的静态文件，放进隔离的 iframe。适合画布、播放器、拖拽编排这类交互。

除了两个按钮，三种方式可以放在任一个扩展点。设置界面可以是 `app`，独立应用也可以只是 `tree`。

### 选型

| 问题 | 选择 | 没有选的 |
| --- | --- | --- |
| 组件树格式 | 自己定的带 `type` 的联合类型，TypeScript 的由 Go 的生成，用同一组样例测试 | 万能 Section：越加越多可选字段。直接传 HTML：无法统一样式也不安全 |
| 局部更新 | 按节点 `id` 替换、插入、删除 | JSON Patch：按路径定位，列表一变就错位 |
| 独立应用隔离 | `sandbox` iframe，不给 `allow-same-origin`，用 `MessageChannel` 通信 | 模块联邦、Web Component：与宿主同源，能读到凭据 |
| 存储 | 每个插件一个 SQLite 文件，宿主负责读写、快照和清理 | 放进主库：一个插件写坏会影响全部，也难以单独回退 |
| 实时更新 | 宿主到浏览器用 SSE，断线后重新打开 | WebSocket：这里只需要单向 |

## 四、协议

### 清单

```json
{
  "id": "bangumi",
  "name": "Anime Tracker",
  "version": "3.0.0",
  "protocol": 1,
  "min_mofubot": "0.2.21",
  "requires": ["ui.tree/1", "storage/1"],
  "command": ["./plugin"],
  "data_version": 2,
  "network": ["api.bgm.tv", "api.bilibili.com"],
  "permissions": [
    { "id": "storage" },
    { "id": "schedule", "reason": "Refresh the broadcast schedule" },
    { "id": "notify", "optional": true, "reason": "Tell you when a new episode airs" }
  ],
  "ui": [
    { "id": "sources", "at": "settings", "audience": "admin", "view": "tree", "title": "Data sources" },
    { "id": "home", "at": "app", "audience": "user", "view": "tree", "title": "My anime", "icon": "eye" }
  ]
}
```

`protocol` 仍是 1，它只表示进程间的握手。旧宿主会忽略不认识的字段，因此界面是可选的插件在旧宿主上照样提供命令。离不开新能力的插件写 `requires` 和 `min_mofubot`：前者让新宿主说清缺什么，后者让旧宿主给出“需要 MofuBot 0.2.21 或更新的版本”。

`initialize` 双向补充：

```json
{ "protocol": 1, "host": "mofubot/0.2.21", "features": ["ui.tree/1", "ui.app/1", "storage/1", "schedule/1"], "granted": ["storage", "schedule"], "config": {}, "data_dir": "/data/plugin-data/bangumi" }
```

### 谁在看

每个界面请求都带 `viewer`，由宿主填写。插件前端传来的同名内容一律丢弃。

```go
// Viewer 是正在看界面的人，由宿主认证。
type Viewer struct {
	Audience string `json:"audience"`          // admin、user、site 或 room
	SiteID   string `json:"site_id,omitempty"` // admin 没有
	UserID   string `json:"user_id,omitempty"` // 与 Scope.Speaker 相同，命令和界面看到同一份数据
	Name     string `json:"name,omitempty"`
	Admin    bool   `json:"admin,omitempty"`   // 是网站管理员

	// 只在 room 时有
	RoomID   string `json:"room_id,omitempty"`
	RoomName string `json:"room_name,omitempty"`
	Manage   bool   `json:"manage,omitempty"` // 能管理这个聊天室
}
```

| 观众 | 怎么认证 |
| --- | --- |
| `admin` | 后台会话。看不到任何人的个人数据，`viewer` 里也没有用户 |
| `user` | 网站签发的短期身份令牌，默认要求登录；聊天平台用一次性登录链接 |
| `site` | 同一张令牌。能不能管理取自令牌里的网站管理员标记 |
| `room` | 令牌加上向网站核对“能不能看这个聊天室、能不能管理”，答复最多沿用 10 秒；Telegram 用它自己的接口核对。查不到的不提供聊天室应用 |

打开、每次操作和建立推送时都重新认证。管理员需要处理个人数据时，只能看到条数和占用，并能按人删除，不能查看内容。

### 组件树

节点只有 `type`、`id`、`children` 和自己的字段。会变化、能操作或保存输入的节点必须有 `id`，同一棵树内不能重复。

| 类别 | 节点 |
| --- | --- |
| 布局 | `stack` `row` `grid` `split` `sidebar` `container` `press` |
| 导航 | `tabs` `breadcrumbs` `link` |
| 内容 | `text` `heading` `markdown` `image` `banner` `gallery` `avatar` `icon` |
| 数据 | `list` `table` `tree` `timeline` `calendar` `chart` `stat` `progress` `tag` |
| 输入 | `form` `field` `search` `filter` |
| 操作 | `button` `menu` `dialog` `drawer` `popover` |
| 状态 | `empty` `failed` `loading` `job` |

响应式不写断点宽度，只写意图：`grid` 给每格最小宽度，`split` 说明窄屏时先显示哪一栏，`sidebar` 说明窄屏时收成抽屉还是放到上面。

海报墙和三栏阅读器的写法：

```json
{ "type": "grid", "id": "shows", "min": "poster", "gap": "m", "children": [
  { "type": "press", "id": "s400602", "label": "葬送的芙莉莲", "action": { "to": "/show/400602" }, "children": [
    { "type": "image", "src": "remote:https://lain.bgm.tv/…/400602.jpg", "ratio": "2:3", "alt": "葬送的芙莉莲" },
    { "type": "text", "text": "葬送的芙莉莲", "style": "title", "lines": 2 },
    { "type": "progress", "value": 0.57, "label": "看到 16 / 28" }
  ]}
]}
```

```json
{ "type": "split", "id": "reader", "narrow": "drill", "active": 1, "panes": [
  { "width": "s", "children": [{ "type": "tree", "id": "feeds", "param": "feed", "branches": [] }] },
  { "width": "m", "children": [{ "type": "list", "id": "articles", "param": "article", "items": [] }] },
  { "width": "fill", "children": [{ "type": "markdown", "id": "body", "text": "", "reading": true }] }
]}
```

Go 里每种节点是一个类型，写错字段在编译时就会发现：

```go
return ui.View{
	Title: "本周放送",
	Children: ui.Nodes{
		ui.Tabs{ID: "day", Param: "day", Items: weekdays, Value: r.Param("day", today)},
		ui.Grid{ID: "shows", Min: "poster", Children: posters(shows)},
	},
}, nil
```

用其他语言写的插件从 `@mofubot/sdk/ui` 得到同样的类型。独立应用经过 `host` 与自己的插件往来：

```ts
import { connect } from "@mofubot/sdk/app"; // 或随网页提供的 ./mofubot/app.js

const host = await connect();
const queue = await host.call<Queue>("queue/list");
host.on("queue/changed", (next: Queue) => render(next));
host.watch(({ dark, lang, route }) => apply(dark, lang, route));
```

限制：深度 24，节点 4000，编码后 1 MB，一次更新 200 处，单个列表 500 项，更多的必须分页。超出时整棵拒绝，开发者在日志里看到是哪个节点、超了什么，使用者看到出错状态，不会悄悄少一截。

### 状态归谁

| 状态 | 归谁 | 放在哪里 |
| --- | --- | --- |
| 实例编号、滚动、焦点、打开的抽屉 | 宿主 | 浏览器内存 |
| 路由和查询参数 | 当前访问者 | 地址，可以分享和返回 |
| 筛选、选中、分页 | 当前访问者 | 也在地址的参数里，控件用 `param` 说明改哪一个，共 2 KB |
| 没提交的表单 | 当前访问者 | 浏览器内存，按节点 `id` 保留，局部更新不会冲掉 |
| 业务数据 | 插件 | 存储，按宿主给的 `viewer` 分开 |

插件处理请求需要的一切都在请求里，因此不需要、也不应该用进程变量记住谁选了什么。

### 方法

| 方向 | 方法 | 作用 |
| --- | --- | --- |
| 到插件 | `ui/open` | 返回整个界面。换路由也用它 |
| 到插件 | `ui/act` | 执行一个组件的操作，返回局部更新、提示、跳转或任务 |
| 到插件 | `ui/close` | 页面关闭、切走或停用，插件收回为它准备的东西 |
| 到插件 | `app/call` | 独立应用转发来的请求，同样带 `viewer` |
| 到插件 | `schedule/run` | 到时间了 |
| 到插件 | `event` | 订阅的事件 |
| 到插件 | `health/check` | 检查数据源。迁移数据在 `initialize` 里完成，不另设方法 |
| 到 MofuBot | `ui/push` | 向一个实例，或某个聊天室、某个人的全部实例推送 |
| 到 MofuBot | `storage/get`、`storage/list`、`storage/write` | 读取、列出、一次写入几条 |
| 到 MofuBot | `call/hold`、`call/release` | 返回以后继续做，进度用 `ui/push` 显示 |
| 到 MofuBot | `notify/send` | 通知本人或聊天室，可以带深链接 |

一次操作：

```json
{ "method": "ui/act", "params": {
  "ui": "home", "instance": "ui_k3v9", "call": "call_…",
  "viewer": { "audience": "user", "site_id": "site_1", "user_id": "user:42", "name": "阿禾" },
  "lang": "zh",
  "route": { "path": "/show/400602", "query": { "filter": "watching" } },
  "action": "progress", "args": { "id": 400602 }, "form": { "episode": 17 } } }
```

```json
{ "result": {
  "ops": [{ "op": "replace", "id": "s400602", "nodes": [{ "type": "progress", "id": "s400602", "value": 0.61, "label": "看到 17 / 28" }] }],
  "toast": { "text": "记下了，看到第 17 集", "tone": "mint" } } }
```

次序与并发：

- 同一个实例的新 `ui/open` 会取消没做完的旧的，旧的结果不会再给浏览器。`ui/act` 之间不取消，因为可能已经写了数据。
- 操作默认在完成前禁用自己。写操作带 `key`，同一个 `key` 60 秒内只执行一次，双击和断线重试不会做两遍。
- 找不到更新里的 `id` 时，宿主重新 `ui/open`，不会显示拼错的界面。
- 换路由、关闭页面、切换插件和停用都会取消未完成的请求并发 `ui/close`。5 分钟没有请求、也没有连着推送的实例自动关闭。

### 存储、任务和通知

存储按 `插件 / 范围 / 归属 / 集合 / 键` 保存。范围是 `plugin`、`site`、`room`、`user`，归属由正在处理的这次调用决定：宿主给每次调用一个编号，插件读写时带上它，调用结束后失效，因此插件不能自己写别人的编号。后台任务要遍历全部用户时单独申请 `users.read`。

```go
type show struct { Title string; Watched int }
var shows = plugin.Collection[show]{Name: "shows", Scope: plugin.PerUser}

err := shows.Update(ctx, host, "400602", func(s *show) error { s.Watched = 17; return nil })
```

定时写在能力里，最短 1 分钟，同一任务不会同时跑两次，错过的只补一次。

通知只能发给用过插件的人和聊天室，由宿主记下。在平台私聊里用过的发到私聊，否则写进网站聊天窗口的对话。每人每插件每天 20 条，本人用 `/notify off` 关掉。

长任务没有单独的进度界面：任务属于插件自己的业务，进度条放在它自己的界面里更自然。宿主只让这次调用在返回以后继续有效，最长 30 分钟，插件停下时收回。

数据来源的检查结果先写进日志。后台单独显示它的界面等设计稿确认。

## 五、兼容、安全与迁移

### 兼容

| 组合 | 结果 |
| --- | --- |
| 旧插件，新宿主 | 不用改。原来的页面收进“插件应用”，原地址仍能打开 |
| 界面可选的新插件，旧宿主 | 命令和工具照常，没有界面 |
| 离不开新能力的插件，旧宿主 | 市场里不能选，写明需要的版本 |
| 新插件，缺少某项能力的新宿主 | 安装时说明缺少哪一项 |

同一主版本里只加字段和节点。不认识的节点由新版 SDK 写的 `fallback` 代替，没有时显示“需要更新 MofuBot”。

### 数据版本与回退

1. 新版的 `data_version` 更大时，启动前先给它的存储留一份底，保留最近 3 份。
2. `initialize` 带上 `migrate_from`，插件改好数据再返回。报错或超过 5 分钟就恢复留的底。
3. 正在运行的插件换版本后没有启动成功，程序、设置和数据都换回去，并说明原因。
4. 旧版读不了现在的数据时，先问是否恢复到升级前（丢掉之后的记录），不同意就不换。

### 权限

| 权限 | 宿主能不能拦住 |
| --- | --- |
| `storage` `notify` `schedule` `uploads` `users.read` `rooms.read` `models` `search` `render` | 能。都要经过宿主，没有授权就拒绝 |
| 清单里的 `network` | 不能。插件进程自己联网，这一项只是告知。独立应用的前端由 CSP 拦住 |

- 安装时按“会联系谁、能看到什么、会主动做什么”列出。升级只列出多出来和去掉的。
- 新版要了更多权限时不自动更新，等管理员同意。
- 可选权限可以不给，插件从 `granted` 得知。

### 信任边界

**前端隔离不是完整的沙箱。** 需要分开看：

- **插件进程**与 MofuBot 用同一个系统用户运行，能读到数据目录里的一切。权限只约束宿主提供的能力，约束不了恶意程序。所以仍然只有管理员能安装，界面上仍写明“只安装你信任的”。要真正隔离需要独立的系统用户或容器，不在这一次的范围内。
- **独立应用的前端**在不透明来源的 iframe 里运行，读不到宿主页面、凭据、`localStorage` 和其他插件。

独立应用的约束：

| 项目 | 做法 |
| --- | --- |
| 沙箱 | `allow-scripts allow-forms allow-downloads`，不给 `allow-same-origin`、`allow-top-navigation`、`allow-popups` |
| 资源地址 | 打开时签发的短期地址，只能读安装包 `web/` 里的文件，路径检查沿用 `os.Root` |
| CSP | `default-src 'none'`，脚本、样式、图片、字体只能来自自己的资源地址，`connect-src 'none'`，`form-action 'none'` |
| 通信 | 只认这个 iframe 的 `contentWindow`，握手后改用 `MessagePort`。方法白名单，每条 256 KB，每秒 30 次 |
| 外部图片 | `remote:` 由宿主代取并缓存，只接受公开的 HTTPS 地址，沿用读取网页时的内网检查。访客的浏览器不直接连接来源 |
| 外链 | 由宿主显示目标域名后再打开 |

### 资源限制

每个插件同时最多 32 个界面请求，每个人 8 个；界面 20 秒超时，任务另算。安装包 128 MB，其中前端 32 MB；上传单个 20 MB。存储默认每插件 512 MB，每人 8 MB。Linux 上每 5 秒看一次进程占用的内存，默认上限 1 GB，用 `MOFUBOT_PLUGIN_MEMORY` 调整，超出后按崩溃处理并写明原因。没有用更小的默认值，以免原来正常的插件升级后停下。

### 停用与卸载

停用：取消请求、关闭实例和推送、停下定时、撤下入口，数据保留。卸载：先说明会删除多少记录和文件，可以下载一份再删；程序、存储、快照、上传、授权、入口次序和前端缓存一起清理。

## 六、三个验收案例

| | 追番助手 | 点歌台 | RSS 阅读器 |
| --- | --- | --- | --- |
| 观众 | 个人 | 聊天室 | 个人；订阅源由管理员在插件设置里管 |
| 界面 | 组件树 | 独立前端应用 | 组件树 |
| 骨架 | 顶部星期导航，2:3 海报墙，进入详情 | 大封面和控制区，右侧队列抽屉 | 目录、列表、正文三栏 |
| 手机 | 海报两列，详情整页 | 封面在上，队列从底部拉起 | 逐级进入，返回保留位置 |
| 验证的能力 | 路由、按人隔离、通知、局部更新 | 推送、按聊天室隔离、权限、任务 | 选中状态、未读、分页、返回位置 |

配合的无界面和轻量例子：天气、汇率、每日一言、万年历和摸鱼日历不加任何界面；追番助手的数据源检测放进插件设置。

验收用真实的安装包：安装、授权、启用、操作、两个用户和两个聊天室互不可见、伪造身份被拒绝、停用后请求中断、升级迁移、起不来自动换回、手动回退、卸载清理。

## 七、分阶段

| 阶段 | 内容 | 要等设计稿 |
| --- | --- | --- |
| 1 运行时 | 宿主识别插件；`requires` 与能力协商；权限声明、比较和执行；升级失败自动换回；存储、快照与迁移 | 否 |
| 2 协议 | `Viewer`、`ui/*`、组件树类型与校验、次序与重复保护、推送；Go 与 TypeScript SDK | 否 |
| 3 后台 | 组件树渲染器、设置扩展、“插件应用”、安装与升级的权限说明、市场预览 | 是 |
| 4 应用 | 个人与聊天室外壳、聊天室权限核对、独立前端应用 | 是 |
| 5 后台任务 | 定时、任务进度、通知、事件、健康检查、持久日志 | 状态界面要等 |
| 6 案例 | 三个案例、示例插件、开发文档、真实安装包的浏览器测试 | 是 |

阶段 1 到 5 已随 0.2.21、0.2.22、0.2.24、0.2.26 和 0.2.27 发布。每阶段单独合并，使用者能察觉到变化时才发版。前一阶段发布后，旧插件的行为都不变。
