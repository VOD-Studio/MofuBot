# 编写插件

插件是由 MofuBot 启动的独立程序，可以提供工具、命令、钩子、模型来源和界面。它崩溃时不影响 MofuBot，会自动重启；连续失败 5 次后停止，等管理员处理。

> 插件与 MofuBot 使用同一个系统用户运行，不是安全沙箱。安装插件等于信任它的作者，因此只有后台管理员可以安装。

## 安装包

一个 zip 文件，根目录或唯一的顶层目录中包含 `plugin.json`：

```json
{
	"id": "weather",
	"name": "Weather",
	"version": "1.0.0",
	"description": "Weather, with a reminder before rain.",
	"locales": { "zh": { "name": "天气", "description": "查天气，下雨前提醒。" } },
	"network": ["api.example.com"],
	"protocol": 1,
	"command": ["./plugin"],
	"platforms": { "linux/arm64": ["./plugin-arm64"] },
	"config": [
		{
			"key": "city",
			"label": "Default city",
			"type": "text",
			"help": "Used when no city is given.",
			"locales": { "zh": { "label": "默认城市", "help": "没写城市时查这里。" } }
		},
		{ "key": "api_key", "label": "API Key", "type": "secret", "required": true }
	]
}
```

- `name`、`description` 和配置项的 `label`、`help` 用英文，其他语言写在各自的 `locales` 里，键是 `zh`、`ja`。没有写的语言显示英文。
- `icon` 是[后台图标](../../web/src/admin/shared/ui/icons.ts)的名称，省略时用首字母代替。
- `network` 列出会联系的域名，不联网写 `[]`。安装前会给管理员看，不作限制；省略时显示作者没有说明。
- `channels` 是支持的渠道列表，如 `["site", "telegram", "qq", "weixin", "api"]`。省略或包含 `"*"` 表示全渠道通用；只适用于特定渠道的插件（例如群管插件仅限 `telegram`）请明确声明，不适用的渠道不会加载此插件。
- `min_mofubot` 是能运行它的最低 MofuBot 版本，低于它时装不了。
- `requires` 是离不开的能力，现在有 `storage/1`（保存数据）和 `ui.tree/1`（组件界面）和 `ui.app/1`（[独立前端](#独立前端)，以及给网站和聊天室看的应用），缺少时装不了，并告诉管理员缺哪一项。比 0.2.21 旧的版本不认识这个字段，要同时写 `min_mofubot`。
- `previews` 是市场里的[预览图](#图片和预览图)，最多 8 张。
- `permissions` 是申请的[权限](#权限)，`data_version` 是[存储](#保存数据)里数据格式的版本。
- 配置项的 `help` 收在标题旁的问号里，不看就会填错的提醒写在 `note`，它一直显示。
- 在 `plugin.json` 头部添加 `"$schema": "./plugin.schema.json"` 可在编辑器中获得自动补全与字段提示。

- `id` 安装后不变。从同一来源安装同一 `id` 的新包即为升级，设置与数据保留；来源不同时先停用并清空配置。
- `command` 以 `./` 开头时相对插件目录查找。官方镜像不含 shell 和脚本解释器，请打包静态编译的程序。
- `config` 的类型有 `text`、`secret`、`number`、`boolean`、`select`。`secret` 加密保存，不会再次显示。

在后台“能力 → 插件”里上传后默认停用，填好配置再启用。

### 插件目录

把下面这样的 JSON 放在任意 https 地址上，别人在后台市场的“插件目录”里填上它，就能直接安装、更新和换版本：

```json
{
  "plugins": [
    {
      "id": "hello",
      "name": "Hello",
      "description": "Says hello.",
      "locales": { "zh": { "name": "打招呼", "description": "会说你好。" } },
      "author": "Author",
      "homepage": "https://example.com/hello",
      "network": [],
      "capabilities": { "commands": [{ "name": "hello", "description": "Say hello" }] },
      "versions": [
        {
          "version": "1.1.0",
          "date": "2026-12-27",
          "notes": "Remembers your name",
          "notes_locales": { "zh": "会记住你的名字" },
          "download": "hello-1.1.0.zip",
          "sha256": "安装包的 SHA-256，64 位十六进制"
        },
        { "version": "1.0.0", "download": "hello-1.0.0.zip", "sha256": "…" }
      ]
    }
  ]
}
```

- `download` 可以写相对地址。缺少标识、校验和或版本的不会列出，下载内容与校验和、标识或版本号不符时不会安装。
- 版本号按[语义化版本](https://semver.org/lang/zh-CN/)比较，不必排好顺序。带连字符的（如 `1.2.0-beta.1`）是测试版，不会自动装上。
- 每个版本可以写 `min_mofubot`。`name`、`icon`、`network`、`permissions`、`pages`、`ui` 等与 `plugin.json` 相同，管理员安装前就能看到它要什么、会出现在哪里。`previews` 的 `src` 写图片的 https 地址。
- `capabilities` 用来在安装前告诉管理员会多出哪些工具和命令，内容与 `initialize` 的结果相同，省略时不显示。也可以把它存成 `capabilities.json` 放进安装包，停用时后台仍能列出用法。
- 只有一个版本时，可以省略 `versions`，把 `version`、`download` 和 `sha256` 直接写在插件上。

## 用 Go 编写

```go
package main

import (
	"context"
	"encoding/json"

	"github.com/VOD-Studio/mofubot/sdk/plugin"
)

func main() {
	(&plugin.Plugin{
		Tools: []plugin.Tool{{
			ToolInfo: plugin.ToolInfo{Name: "ping", Title: "问候", Description: "测试用。", ReadOnly: true},
			Run: func(context.Context, json.RawMessage, plugin.Scope) (plugin.Result, error) {
				return plugin.Result{Text: "pong"}, nil
			},
		}},
	}).Serve()
}
```

完整示例见 [`examples/plugin-toolbox`](../../examples/plugin-toolbox)，打包：

```bash
CGO_ENABLED=0 go build -o plugin ./examples/plugin-toolbox
zip -j toolbox.zip plugin examples/plugin-toolbox/plugin.json
```

## 能力

| 能力 | 说明 |
| --- | --- |
| 工具 | 由模型决定何时使用。没有标记 `read_only` 的工具每次执行前都要用户在窗口中同意，聊天室里不提供；只改动说话的人自己存在插件里的数据时标记 `own_data`，不用同意，聊天室里也能用；`admin` 工具只给网站管理员 |
| 命令 | 用户在窗口或聊天室里输入 `/名称 参数` 直接执行，不经过模型。名称建议用英文，说明写中文，`aliases` 里可以放中文名。聊天室里不用 @，结果所有人都能看到。`description` 用英文，其他语言写在 `locales` 里，工具的 `title` 也一样 |
| `before` 钩子 | 在回答前改写用户的话，或直接给出回答。聊天室里只在有人找 MofuBot 说话时调用，旁听到的消息不经过它 |
| `context` 钩子 | 为这一轮补充背景信息 |
| `after` 钩子 | 回答保存后执行，聊天室里是发出之后 |
| `state` 钩子 | 按需返回角色状态快照（`state/snapshot`），宿主按 `valid_until` 缓存。可附带行为建议与轻量声音提示，适合零定时器的惰性计算插件 |
| `decide` 钩子 | 在宿主决定是否参与聊天前返回行为建议（`hook/decide`，300 毫秒超时），仅在需要检查本条消息时实现 |
| `voice` 钩子 | 在语音合成前返回供应商无关的演绎建议（`hook/voice`，300 毫秒超时，需申请 `voice.direct` 权限），由宿主按模型能力转换并控制标签冷却与零泄漏 |
| `message`、`member` 钩子 | 先看到聊天室里的每条消息，收到群成员的变化，见[聊天平台](#聊天平台) |
| `press` 钩子 | 接住插件发出的按钮 |
| 模型来源 | 出现在后台“能力 → 模型”的来源种类中，支持流式输出、工具调用与内容检索用的文本向量 |

`state`、`decide` 与 `voice` 钩子超过 300 毫秒会被跳过，其余钩子上限为 5 秒，工具和命令的上限是 2 分钟。插件能看到用户在该网站的标识、名称、稳定人设编号（`persona_id`）、对话场景（`scene`）和对话内容，拿不到登录凭据。自己写文件保存个人数据时用 `speaker` 区分：`owner` 在聊天室里是整个聊天室。用[存储](#保存数据)时不用自己区分。

## 保存数据

申请 `storage` 权限后，数据交给 MofuBot 保存。它按正在处理的这次调用决定数据归谁，插件拿不到、也改不了别人的：

```go
type Show struct {
	Title   string
	Watched int
}

var shows = plugin.Collection[Show]{Name: "shows", Scope: plugin.PerUser}

func watch(ctx context.Context, args string, _ plugin.Scope) (plugin.Result, error) {
	err := shows.Update(ctx, host, args, func(s *Show) error { s.Watched++; return nil })
	return plugin.Result{Text: "记下了"}, err
}
```

`host` 在 `Init` 里收到。要把工具、命令或钩子收到的 `ctx` 原样传进去，这次调用结束后它就失效。

| `Scope` | 归谁 | 什么时候能用 |
| --- | --- | --- |
| `PerUser` | 说话的人，窗口和聊天室里是同一份 | 处理调用时 |
| `PerRoom` | 聊天室 | 处理聊天室里的调用时 |
| `PerPersona` | 当前网站里的这个人设（按稳定 `persona_id`，改名不漂移） | 处理调用时 |
| `PerSite` | 网站 | 处理调用时 |
| `PerPlugin` | 插件自己 | 随时 |

- `Update` 读出来改过再写回，期间被别处改过会重新执行一次，不会丢掉别人的改动。`change` 返回错误时不写。
- 一条最多 1 MB，每个人最多 8 MB，一个插件最多 512 MB。列表每页最多 500 条，用 `next` 翻页。
- `All` 列出所有归属的数据，给定时整理这类后台工作用。读所有人的数据需要 `users.read` 权限。
- 停用和升级后保留，卸载时删除，也会放进后台的备份。

### 改数据格式

改了格式就把 `data_version` 加一，并写 `Migrate`。升级后第一次启动时先执行它，再执行 `Init`：

```go
Migrate: func(ctx context.Context, h *plugin.Host, from int, p plugin.InitializeParams) error {
	list, next, err := shows.All(ctx, h, "")
	// 逐条改好，用 shows.PutFor(ctx, h, e.Owner, e.Key, v) 写回，next 不为空时继续
},
```

- 执行前 MofuBot 会留一份底，返回错误或超过 5 分钟时恢复原样，并换回旧版。
- `from` 是 0 时表示以前没有用过存储，可以把 `data_dir` 里的旧文件搬进来。旧文件别删，换回旧版时还要用。
- 管理员换回读不了新格式的旧版时，要先同意恢复到升级前，之后的记录会丢掉。最多留 3 份底。
- 第一次安装时不执行。只加可以省略的字段不用改版本。

自己写在 `data_dir` 里的文件不会跟着留底和恢复。

## 权限

```json
"permissions": [
	{ "id": "storage", "reason": "Keeps each person's shows.", "locales": { "zh": "保存每个人追的番。" } },
	{ "id": "models", "optional": true, "reason": "Writes a short recap." }
]
```

| 权限 | 可以做什么 |
| --- | --- |
| `storage` | 保存数据 |
| `users.read` | 读取存在这个插件里的所有人的数据，没有它时只能读写正在使用的人自己的 |
| `models` | 用后台配置的模型，即 `host/generate`；带上 `images` 时由看图的模型回答 |
| `search` | 检索网站的公开内容，即 `host/search` |
| `render` | 把网页渲染成图片，即 `host/render` |
| `uploads` | 在界面的表单里接收上传的文件 |
| `state.read` | 只读查询其他插件发布的角色状态摘要（`host/state.query`） |
| `mood.read` | 读取宿主维护的角色动态心情（`host/mood.get`） |
| `mood.nudge` | 向宿主提交有界的心情影响建议（`host/mood.nudge`），由宿主限幅并按惯性融合 |
| `voice.direct` | 在语音合成前提供语气、重音与声音事件演绎建议（`hook/voice`） |
| `events.chat` | 订阅群聊、撤回、回复、语音、角色切换等聊天事件（`events/1`） |
| `events.lifecycle` | 订阅插件启停、渠道上下线、公开心情变化等生命周期事件（`events/1`） |
| `events.plugin` | 发出并订阅插件命名空间自定义事件（`plugin.<id>.*`） |
| `schedule` | 登记和管理宿主持久化定时任务（`schedule/1`） |
| `notify` | 发送受安静时段、退订与日限额保护的主动通知或主题广播（`notify/1`） |
| `chat.read` | 看聊天室里的每条消息、附件和成员变化（`chat/1`） |
| `chat.send` | 在聊天平台的聊天室和私聊里发消息，接住按钮（`chat/1`） |
| `chat.moderate` | 删别人的消息、禁言、踢出和封禁（`moderation/1`） |
| `service.call` | 调用其他插件公开的服务方法，也可缩小为 `service.call:<目标ID>`（`services/1`） |

- 写了 `permissions` 就只能用列出来的，没有权限的请求会失败。省略时可以用 `models`、`search`、`render`。
- `optional` 的权限默认没有，管理员给了才有，启动时从 `granted` 得知；新能力也可以在 `Init` 里用 `p.HasFeature("behavior/1")` 软探测以兼容旧版 MofuBot。
- 新版比现在多要了必需的权限，或 `network` 里多了网站时，不会自动更新，要管理员手动更新。
- 权限只约束经过 MofuBot 的请求。插件进程可以自己联网和读写文件，联网写在 `network` 里告诉管理员。

## 角色状态、行为决策与语音演绎

> 从 0.2.27 起可用，分别对应 `state/1`、`behavior/1`、`voice/1` 与 `scope/2`（兼容旧宿主时可在 `Init` 里用 `p.HasFeature(...)` 软探测）。

- **惰性角色状态（`State`）**：适合角色日常、作息、健康等不需要定时轮询的插件。实现 `p.State` 返回 `StateSnapshot`（含 `ValidUntil`、状态摘要、可选的 `Behavior` 发言倍率/软沉默建议和轻量 `VoiceCue` 声音提示），宿主按 `ValidUntil` 缓存并在停用插件时自动清理；需要主动刷新时再调用 `host.StatePublish`。
- **发言前行为建议（`Decide`）**：当插件需要根据当前一句话（`Scope.CleanText`、`Scope.Scene`）实时调整旁听参与度（例如命中群内暗号）时实现 `p.Decide`，300 毫秒超时且触发连续失败保护。宿主保留最终仲裁权：管理员命令、私聊、明确提及与安全策略优先于插件建议。
- **动态语音演绎（`Voice`）**：申请 `voice.direct` 权限后，在 `p.Voice` 返回供应商无关的演绎提示（语气、语速、声音细节事件 `Cue`），由宿主根据语音模型能力转换并自动控制出现频率、冷却时间与安慰优先，确保音频标签绝不泄漏到文字与记忆中。

## 事件、定时任务、主动通知与跨插件服务

> 从 0.2.28 起可用（0.2.31 补齐 `plugin.stopped`、`message.deleted` 等事件），分别对应 `events/1`、`schedule/1`、`notify/1`、`services/1`。

- **异步事件（`Events` + `OnEvent`）**：在 `p.Events` 列出订阅的事件（支持通配符如 `message.*`、`plugin.rhythm.*`），事件在后台异步投递，不阻塞对话。内置事件包括 `message.received`、`message.deleted`、`reply.sent`、`voice.sent`、`character.woken`、`persona.changed`、`mood.changed`（仅公开心情）、`channel.connected`、`channel.disconnected`、`plugin.started`、`plugin.stopped`。发出自定义事件时使用 `host.EventEmit`，名称须以 `plugin.<自身ID>.` 开头。
- **持久化定时任务（`OnSchedule`）**：申请 `schedule` 权限后，用 `host.ScheduleSet` 登记一次性（`once`）、定时表达式（`cron`）或定周期（`interval`）任务，支持时区与错过策略（`skip` / `run_once`）。宿主持久化并在插件停用时暂停触发、卸载时清理。
- **受控主动通知（`notify/1`）**：申请 `notify` 权限后，调用 `host.NotifySend` 向当前调用绑定的聊天室或用户发送通知，或通过 `host.NotifySubscribe` / `host.NotifyPublish` 按主题扇出。宿主统一执行安静时段、用户退订（`/mute`）、每日配额、屏蔽词和按 `idempotency_key` 幂等去重，所有投递与抑制原因可在后台“诊断”页查看（不含私聊与正文）。
- **跨插件服务（`Services`）**：提供方在 `p.Services` 登记方法名与处理器；调用方申请 `service.call` 或 `service.call:<目标ID>` 后通过 `host.ServiceCall` 调用。目标停用或未安装时返回错误码 `-32020`，调用方应优雅降级。

## 聊天平台

> 从 0.2.35 起可以用，在 `requires` 里写 `chat/1`，要管群再写 `moderation/1`。类型都在 [`chat.go`](chat.go)。

现在只有 Telegram 支持按钮、附件和管群，别的平台会返回 `ErrUnsupported`。平台的令牌不会交给插件，动作由 MofuBot 执行，每次都检查权限和使用范围。

### 看消息

```go
Message: func(ctx context.Context, p plugin.MessageParams) (plugin.MessageResult, error) {
	m := p.Message
	if m.Sender.Manage || !isAd(m) {
		return plugin.MessageResult{}, nil
	}
	err := host.ChatModerate(ctx, plugin.ChatModerateParams{Room: m.Room, Action: plugin.ModerateDelete, MessageIDs: []string{m.ID}})
	return plugin.MessageResult{Handled: err == nil}, err
},
```

- 在 MofuBot 理会这条消息之前执行，最长 2 秒，期间同一个机器人收到的消息都等着。看图、问模型这类慢的事放进 [`host.Background`](#返回以后继续做)。
- `Handled` 为真时到此为止：不执行里面的命令，不接话，别的插件也收不到。能管群的插件先看到。出错或超时当作没有处理。
- 改过的消息也会来，`Edited` 为真。自己发的不会来。私聊的也会来，`Direct` 为真。
- `Text` 是原文。转发的看 `Forward`，藏在文字后面和按钮上的网址在 `Links`，附件在 `Attachments`，只有说明，要内容时用 `host.ChatMedia` 存成文件，最大 20 MB。
- `host.ChatMessages` 查聊过的话。工具、命令和事件里的 `Scope.Message` 是引起它的那条消息，都要 `chat.read` 权限。只给群管理员用的，检查 `Scope.Message.Sender.Manage`。
- 分话题的群，每个话题是一个聊天室，`GroupID` 相同。禁言和封禁对整个群有效，记录处罚时用它。

`Member` 收到进群、离开和身份的变化，机器人要是群管理员。`Change` 是 `announced` 时，说的是群里“某人加入了群组”那条消息，名字里常常夹着广告，可以按 `MessageID` 删掉。

Telegram 还会报告限制（`restricted`）、解除限制（`unrestricted`）、封禁（`banned`）和解除封禁（`unbanned`）。用 `By` 区分操作人；`By.Self` 是本机器人操作的回执，不能再处罚一次。限制可能只涉及部分权限，不等于封号。

有 `chat.moderate` 权限的插件，命令默认只在帮助里列出，避免在 Telegram 菜单里点一下就执行。约定 `/moderation` 只给群管理员打开面板，`/appeal` 只在私聊中打开申诉入口。命令和按钮都应在操作前重新检查本人和实际权限，不能把菜单当成授权。

### 发消息和按钮

```go
sent, err := host.ChatSend(ctx, plugin.ChatSendParams{
	Room: p.Room, Text: "<@" + p.Person.ID + "> 点一下再说话", Mentions: []plugin.ChatPerson{p.Person},
	Buttons: [][]plugin.ChatButton{{{Text: "我是人", Data: "ok:" + p.Person.ID}}},
})
```

- 不经过模型，也不受安静时段和每日条数的限制，发多少由插件自己控制，要给管理员一个开关。`notify` 才有这些限制。Telegram 一个群每分钟大约收 20 条，超过时 MofuBot 最多等 30 秒再试一次。
- `Text` 最多 4000 字，超过时返回错误，不会替你分成几条。`Markdown` 为真时可以写 `**加粗**`、`` `代码` `` 和 `[文字](https://…)`，别人写的内容先用 `plugin.EscapeChat` 处理。`NoPreview` 不显示网址的预览。
- `Room` 可以存下来以后用，不需要正在处理的调用，后台界面里也能发。写了 `Person` 就私聊发给他，他没有找机器人说过话时返回 `ErrRefused`。
- 点了按钮执行 `Press`，返回的 `Toast` 只有点的人看得到。按钮不会自己消失，做完用 `host.ChatEdit` 改掉。**群里谁都能点，`Data` 也可能是伪造的，一定要检查 `p.Person`。**

### 管群

`host.ChatModerate` 的动作有 `delete`、`mute`、`unmute`、`kick`、`ban`、`unban`。

- 群主、管理员和机器人自己动不了，他们说的话也删不掉。每次动手前都向平台查一遍，查不到时也不动手。只能用在群里，私聊里的消息删不了。
- 做了什么都写进插件的日志。
- Telegram 只能删 48 小时以内的消息。在超级群里封禁一个人，他说过的话会一起消失，解除后也回不来；`kick` 不删。
- 禁言和封禁不足一分钟的按一分钟算，`Seconds` 是 0 时一直有效。

误伤一个人比放过一条广告更糟。新写的规则先只记录不动手，看过一阵再打开。

## 返回以后继续做

> 从 0.2.30 起可以用，在 `requires` 里写 `background/1`。

工具、命令和定时任务都有时限。导入、整理这类要等很久的事，用 `host.Background` 放到返回以后做，最长 30 分钟，读写的仍是同一个人、聊天室或网站的数据：

```go
err := host.Background(ctx, func(ctx context.Context) {
	for _, item := range items {
		// 存好这一项，再用 host.Push 更新开着的界面里的进度条
	}
	// 需要 notify 权限
	_, _ = host.NotifySend(ctx, plugin.NotifySendParams{IdempotencyKey: "import-" + batch, Text: "导入好了"})
})
return plugin.Result{Text: "开始导入，做完告诉你"}, err
```

- 要用传给函数的 `ctx`，外面那个在返回后就失效。
- 一个插件同时最多 32 件，超过时 `Background` 返回错误。
- 插件停用、更新或重启时会中断。要能从停下的地方接着做，就把进度存起来，再由定时任务继续。

## 检查数据来源

> 从 0.2.30 起可以用，在 `requires` 里写 `health/1`。

```go
Health: func(ctx context.Context) []plugin.Health {
	err := ping(ctx)
	return []plugin.Health{{Name: "番剧数据", OK: err == nil, Note: "连不上"}}
},
```

启动后和之后每 10 分钟执行一次，最长 1 分钟，最多 20 项。结果有变化时 MofuBot 写进插件的日志和后台的运行日志，不用自己重复记。这时没有正在使用的人，只能读写 `PerPlugin` 的数据。

## 测试

`plugintest` 在测试里按真正的协议运行插件，数据也真的保存，不用安装：

```go
s := plugintest.Start(t, newPlugin(), plugintest.Options{Config: map[string]any{"sides": 6}})
got, err := s.Command(t.Context(), plugin.Scope{SiteID: "site", Speaker: "user:1"}, "memo", "周六浇水")
```

群里的事用 `plugintest.NewRoom`：把 `room.Host` 填进 `Options.Host`，用 `Message`、`Member`、`Press` 和 `Say` 触发，再用 `room.Posts()` 和 `room.Actions()` 看插件说了什么、处罚了谁。

`Health` 执行一次数据来源的检查。用同一个 `StoreDir` 运行两次可以检查重启后的数据，写上 `MigrateFrom` 可以检查更新数据格式。完整的例子见 [`examples/plugin-toolbox/main_test.go`](../../examples/plugin-toolbox/main_test.go)。

## 后台页面

最简单的写法，适合看状态和做简单配置。在 `plugin.json` 的 `pages` 里声明页面，启用后出现在后台的“插件应用”里：

```json
"pages": [{ "id": "board", "title": "Check-ins", "locales": { "zh": "签到簿" }, "icon": "diary" }]
```

管理员打开时 MofuBot 用 `page/open` 索取内容，插件只给文字、数字和按钮，样子由后台决定，手机上也能看：

```go
Pages: []plugin.PageHandler{{
	ID: "board",
	Open: func(ctx context.Context, p plugin.PageParams) (plugin.Page, error) {
		return plugin.Page{Sections: []plugin.Section{{
			Title:   "Members",
			Items:   []plugin.Item{{Title: "Alice", Text: "Streak 3 days"}},
			Buttons: []plugin.Button{{Action: "reset", Label: "Reset", Confirm: "Reset everything?"}},
		}}}, nil
	},
	Act: reset,
}},
```

每一块可以有图片、标题、文字、数字、进度条、列表、表单和按钮。`lang` 是后台正在用的语言，文字按它写好再返回。点按钮时调用 `page/act`，带上 `action`、`value` 和这一块表单里填的内容，返回更新后的整个页面；`notice` 是执行后的一句提示，`confirm` 会先问一遍再执行。`refresh` 让页面定时重新索取，最短 5 秒。页面只有后台管理员能打开。完整示例见官方插件仓库的 [`checkin/internal/checkin/page.go`](https://github.com/VOD-Studio/MofuBot-Plugins/blob/main/plugins/checkin/internal/checkin/page.go)。

## 组件界面

> 在 `requires` 里写 `ui.tree/1`。`admin` 界面从 0.2.24 起可以用，其他观众从 0.2.26 起，`min_mofubot` 也要写上。

需要自己安排布局、分页、筛选、弹窗，或让每个用户看到自己的内容时，用 `ui`。[`examples/plugin-screens`](../../examples/plugin-screens) 把每一种组件、位置和观众都用了一遍，装上就能边点边看代码：

```bash
make screens   # 得到 bin/screens.zip
```

声明界面：

```json
"ui": [
  { "id": "sources", "at": "settings", "audience": "admin", "title": "Feeds", "locales": { "zh": "订阅源" } },
  { "id": "shows", "at": "app", "audience": "user", "title": "Shows", "locales": { "zh": "追番" } }
]
```

`at` 是出现的位置，`audience` 是给谁看，两者分开选。先想清楚要不要界面：只有命令和工具的插件不用写；再复杂的配置也放在 `settings`，不占导航；有独立业务的才用 `app`，每种观众最多一个，里面用路径分页。一个插件最多登记 16 个界面。

| `at` | 位置 | `audience` |
| --- | --- | --- |
| `settings` | 插件详情的一栏，排在最前面 | `admin` |
| `app` | 独立的应用。给管理员的收在“插件应用”里，由管理员决定要不要固定到侧栏；其他的有自己的网页 | 四种都行 |
| `overview.card` | 概览的小组件，管理员自己加上才显示。不收推送，要更新就写 `Refresh` | `admin` |
| `robot.tab` | 机器人编辑页的一栏，`r.Context["robot"]` 是正在编辑的机器人 | `admin` |
| `chat.toolbar` | 聊天窗口输入框旁的一个按钮 | `user` |
| `message.menu` | 聊天窗口里一条消息的菜单中的一项 | `user` |

| `audience` | 谁能看 | 看到的 |
| --- | --- | --- |
| `admin` | 后台的管理员 | 插件自己的数据，不含任何人的 |
| `user` | 登录网站的用户，或在聊天平台上私聊的人 | 只有自己的 |
| `site` | 登录网站的用户，`r.Viewer.Admin` 说明是不是网站管理员 | 整个网站共用一份 |
| `room` | 现在在聊天室里的人，`r.Viewer.Manage` 说明能不能管理 | 每个聊天室共用一份 |

`chat.toolbar` 和 `message.menu` 只是按钮，不用写 `Open`，点了就以 `plugin.ActionRun` 执行 `Act`。`message.menu` 的 `r.Context["text"]` 是那条消息的内容，本人点了才会给。返回的 `Toast` 显示给他看，`To` 打开他的个人应用里的这个路径，其他的没有作用。

界面是一棵组件树，类型在 [`ui`](ui/nodes.go) 里，不同的插件可以摆成完全不同的样子：

```go
UI: []plugin.UIHandler{{
	ID: "shows",
	Open: func(ctx context.Context, r plugin.UIRequest) (ui.View, error) {
		day := r.Param("day", "6")
		var posters ui.Nodes
		for _, s := range airing(day) {
			posters = append(posters, ui.Press{ID: s.ID, Label: s.Name, Action: ui.Action{To: "/show/" + s.ID}, Children: ui.Nodes{
				ui.Image{Src: ui.Source("remote:" + s.Poster), Ratio: "2:3"},
				ui.Text{Text: s.Name, Style: "title", Lines: 2},
			}})
		}
		return ui.View{Children: ui.Nodes{
			ui.Tabs{ID: "day", Param: "day", Value: day, Items: week},
			ui.Grid{Min: "poster", Children: posters},
		}}, nil
	},
	Act: act,
}},
```

### 应用的网页

给 `user`、`site` 和 `room` 的应用在 `/app/` 打开，返回、名字和头像由 MofuBot 画好。`ui.View` 里有几项决定整页的样子：

- `Nav` 是应用里的几个部分。电脑上在上面或边栏里，手机上在底部浮动，最多 5 个。
- `Tools` 放在右上角，适合搜索，手机上收成一个图标。
- `Tone` 和 `Dots` 决定整页的底色和圆点。
- `Pane.Head`、`Pane.Foot` 和 `Sidebar.Foot` 固定住，不跟着滚动，放标题、筛选和要一直能点的按钮。

用户从聊天窗口的拼图按钮打开应用，插件也可以在命令、工具和钩子里给出网址：

```go
address, err := host.Link(ctx, "shows", plugin.Route{Path: "/show/42"})
if err == nil {
	text += "\n" + address
}
```

返回错误时不提就好，例如聊天平台上没有设置 `MOFUBOT_PUBLIC_URL`。聊天室的应用只能在那个聊天室里取，回答在群里时别给个人应用的网址，每个人打开看到的都是自己的。

### 选组件

| 想做 | 用 |
| --- | --- |
| 摆放 | `Stack` 上下、`Row` 左右、`Grid` 自动决定列数、`Split` 各自滚动的几栏、`Sidebar` 一窄一宽、`Container` 限宽或垫底色 |
| 走动 | `Tabs`、`Breadcrumbs`、`Link`、`Press`（整块可点） |
| 图文 | `Text`、`Heading`、`Markdown`、`Image`、`Audio`（播放条/试听）、`Gallery`、`Banner`、`Avatar`、`Icon`、`Tag` |
| 数据 | `List`、`Table`、`Tree`、`Timeline`、`Calendar`、`Chart`、`Stat`、`Progress` |
| 填写 | `Form` 和 `Field`（12 种输入）、`Search`、`Filter`、`Toggle`（马上生效的开关） |
| 弹出 | `Dialog`、`Drawer`、`Popover`、`Menu` |
| 状态 | `Empty`、`Failed`、`Loading`、`Job` |

颜色、字体、圆角、深色模式和手机上的排法都由 MofuBot 决定，插件只选语气（`Tone`）和样子（`Look`）。几处容易弄错的：

- 最后一块是 `Split` 或 `Sidebar` 时，它撑满剩下的高度，每栏各自滚动，否则按内容的高度排。
- `Split` 的 `Narrow` 写 `drill` 时，手机上一次看一栏，`Active` 是现在看的那一栏，`Back` 是返回时做什么。表格旁边放编辑栏时适合这样写。
- `Table` 和 `List` 选中的一行按地址判断，默认就选中第一行时用 `Selected` 写明。
- 节点的 `ID` 换了就当作新的，没提交的内容和展开的状态都不留。换一条数据来编辑时把它的标识写进表单的 `ID`。
- 筛选、搜索和排序改变后，`Paging` 的参数自动去掉，从第一页看起。
- `Container` 的 `Surface` 写 `dots` 是带圆点和胶带的操作区，一屏最多放一个。
- `Progress` 和 `Toggle` 的 `Label` 只给读屏用，看得见的说明写在旁边。

图标的名称可以是[后台图标](../../web/src/admin/shared/ui/icons.ts)，或下面这些线条图标：

`alert` `archive` `bell` `bookmark` `calendar` `clock` `cloud` `copy` `database` `dot`（圆点，表示状态）`down` `expand` `external` `film` `filter` `flag` `forward` `globe` `grid` `heart` `hide` `history` `image` `info` `left` `like` `list` `lock` `mail` `minus` `music` `news` `pause` `pin` `place` `play` `previous` `queue` `repeat` `rss` `server` `share` `shuffle` `skip` `sliders` `sparkle` `star` `tag` `timer` `tv` `up` `user` `users` `volume` `wifi`

### 谁记住什么

| 内容 | 谁负责 |
| --- | --- |
| 在哪一页、选中哪一项、筛选、排序、页码 | 地址。控件写上 `Param`，点了就改地址并重新 `Open`，插件从 `r.Param` 读取，所以能返回、刷新和分享 |
| 滚动位置、没提交的表单、打开的弹窗 | 浏览器 |
| 业务数据 | 插件，用上面的[保存数据](#保存数据) |
| 是谁在看 | MofuBot 认证后写在 `r.Viewer`，浏览器自报的不算 |

一个进程同时服务所有人，不要用全局变量记“现在选了哪一个”，不然甲的选择会出现在乙那里。

`user`、`site` 和 `room` 界面要登录才能打开，并且遵守插件“谁能用”的设置，每次操作都重新检查。`room` 界面还会核对他现在在不在聊天室里，数据与聊天室里的命令是同一份。按钮只给能管理的人显示时，`Act` 里也要再检查一次 `r.Viewer.Manage`。`admin` 界面不代表任何用户，读写 `PerUser`、`PerSite` 和 `PerRoom` 的数据会失败，管理员因此看不到别人的私人数据。

### 操作和更新

`Action` 说明点下之后做什么，只写一项：`Do` 交给 `Act`，`To` 换路径，`Set` 改地址参数，`Open` 打开弹窗，`Href` 打开外面的网址。`Act` 返回的 `ui.Reply` 可以只换掉几个节点（`Ops`，按 ID 找）、提示一句（`Toast`）、标出表单哪一项不对（`Errors`），或重新索取整个界面（`Reload`）。

- 换路径时没做完的 `Open` 会取消，后来的结果不会被先前的盖掉。`Open` 里不要改数据。
- 双击和断线重试只执行一次。操作开始后，即使浏览器关了也会做完。
- 每个插件同时处理 32 个界面请求，每人 8 个，再多的会提示稍等。一次操作最多 20 秒。更久的先返回一个 `ui.Job`，在后台做，用 `host.Push` 更新进度。
- 数据变了用 `host.Push` 通知开着的界面，用 `SiteID`、`RoomID` 或 `UserID` 限定给谁。更新几个人时只能用 `Reload`，让每个人各自索取，免得把一个人的内容推给别人。
- 界面关掉、5 分钟没人看、不能再用或插件停用时会收起来，前三种会调用 `Close`。

### 上限

超过上限的界面整个不显示，插件的日志里会写明是哪个节点。

| 内容 | 上限 |
| --- | --- |
| 嵌套 | 24 层 |
| 节点 | 4000 个 |
| 一个列表 | 500 项，更多的用 `Paging` 分页 |
| 编码后 | 1 MB |
| 一次局部更新 | 200 处 |
| 直接写在 `Source` 里的图片 | 256 KB，更大的放进安装包或写 `remote:` |

文字都当作普通文字，Markdown 里的 HTML 不会执行。`Act` 返回的错误会原样给看的人看，写成一句他看得懂的话。

### 图片和预览图

- 自带的图片放在安装包的 `web` 文件夹里，写成 `asset:hill.webp`，不带 `web/`。安装包里别的文件读不到。
- 外面的图片写成 `remote:https://…`，由 MofuBot 代取，看的人的地址不会给到对方。只能是公开的 https 图片，不超过 10 MB。
- 市场里的预览图也放在 `web` 里：`"previews": [{ "src": "asset:previews/home.webp", "title": "Home", "locales": { "zh": "首页" } }]`。手机截图加上 `"phone": true`，显示得窄一些。

### 收文件

申请 `uploads` 权限，在表单里放一个 `Kind` 为 `file` 的 `Field`，用 `Accept` 限制类型。提交后从 `r.File("list")` 得到文件的名字、大小和位置：

```go
f := r.File("list")
if f == nil {
	return ui.Reply{}, errors.New("没有收到文件")
}
raw, err := os.ReadFile(f.Path)
```

一个文件最大 20 MB，一个界面最多同时留 20 个。文件一天后删掉，要留下的挪到 `data_dir`。

## 独立前端

画布、播放器、拖拽这类组件拼不出来的交互，可以自己写网页，用什么框架都行。先看看组件够不够用：组件自动适配主题、手机和读屏，网页要自己做。

在 `ui` 里写 `"view": "app"`，`entry` 是网页在 `web` 文件夹里的位置，省略时是 `index.html`，`requires` 写上 `ui.app/1`。除了两种按钮，任何位置和观众都能用：

```json
{ "id": "queue", "at": "app", "audience": "room", "view": "app", "entry": "queue/index.html", "title": "Queue" }
```

网页引用 MofuBot 随页面提供的两个文件，不用打包进安装包：

```html
<link rel="stylesheet" href="./mofubot/app.css" />
<script type="module">
	import { connect } from "./mofubot/app.js";

	const host = await connect();
	const queue = await host.call("queue/list");
	host.on("queue/changed", (next) => render(next));
	host.on("reload", async () => render(await host.call("queue/list")));
	host.watch(({ route, lang }) => show(route.path, lang));
</script>
```

插件用 `Call` 回应，`r.Viewer` 和组件界面的一样由 MofuBot 填写，网页自报的身份不要信，`Params` 也要检查：

```go
{ID: "queue", Call: func(ctx context.Context, r plugin.AppRequest) (any, error) {
	switch r.Method {
	case "queue/list":
		return songs(ctx)
	case "queue/add":
		var in struct{ Song string `json:"song"` }
		if err := r.Decode(&in); err != nil {
			return nil, err
		}
		next, err := add(ctx, in.Song)
		if err != nil {
			return nil, err
		}
		// 告诉这个聊天室里开着的网页
		_, err = host.Push(ctx, plugin.UIPushParams{UI: "queue", SiteID: r.Viewer.SiteID, RoomID: r.Viewer.RoomID, Event: "queue/changed", Data: next})
		return next, err
	}
	return nil, errors.New("没有这个方法")
}},
```

| `host` | 作用 |
| --- | --- |
| `call(method, params)` | 交给插件处理。连点两下就是两次，改数据的按钮在等结果时先停用 |
| `on(event, handler)` | 插件用 `Push` 发来的消息。`reload` 由 MofuBot 发出，表示刚才断开过，要重新读一遍 |
| `state`、`watch(handler)` | 语言、深浅色、应用里的位置，以及左上角留给返回按钮的大小 |
| `go(to, replace?)` | 换到应用里的另一个位置，写进浏览器的地址，能返回和分享 |
| `ask(question)`、`toast(text)` | 确认和提示，样子和 MofuBot 的一样 |
| `open(href)` | 打开外面的 https 网址，会先问一遍 |
| `upload(file)` | 上传文件，把得到的 `id` 放进 `call` 的参数，插件从 `r.Files` 读取。需要 `uploads` 权限 |
| `resize(height)` | 放在后台的别的页面里时，说明内容有多高 |
| `ready()` | 告诉宿主画面或骨架屏已准备好，平滑淡入展示，避免白屏或加载闪烁 |

用打包工具时，类型和同样的代码在仓库的 [`sdk/typescript/src/app.ts`](../typescript/src/app.ts)。完整的例子见 [`examples/plugin-screens/pad`](../../examples/plugin-screens/pad)，几个人在同一块画布上画。

`mofubot/app.css` 带着字体和颜色变量，跟着深浅色变化：底色 `--card`、`--paper`、`--off`，文字 `--ink`、`--mut`，强调 `--accent`，语气 `--pink`、`--peach`、`--lemon`、`--mint`、`--sky`、`--lilac`，字体 `--font` 和 `--font-cute`。常用的部件有这几个类：

| 类 | 样子 |
| --- | --- |
| `m-btn` | 按钮，`data-kind` 可以写 `primary`、`danger`、`plain`，只有图标时加 `data-icon` |
| `m-field` | 输入框 |
| `m-card`、`m-chip` | 白色的大圆角卡片，小标签 |
| `m-title`、`m-muted` | 标题的字体，次要的文字 |
| `m-spinner`、`m-skeleton`、`m-dot`、`m-enter` | 转圈、加载时的占位、状态圆点、出现时的动画 |

`user`、`site` 和 `room` 的应用左上角是返回和名字，`--lead-width` 和 `--lead-height` 是它占的大小，别把内容放在下面。

网页在隔离的框里运行，这些做不了：

- 没有 `localStorage` 和 Cookie，要留下的交给插件保存。
- 不能自己联网，`fetch` 会被拦下。数据由插件取好再给，外面的图片写成 `remote:https://…` 放在 `Call` 的结果或 `Push` 的内容里，会换成能直接用的地址。
- 只能用自己安装包里的脚本、样式和字体，不能引用 CDN。读不到 MofuBot 的页面和别的插件。

`web` 文件夹最大 32 MB。一次 `call` 最多 256 KB，结果和推送最多 1 MB，每秒最多 30 次。

隔离的只是网页。插件的进程仍在 MofuBot 的主机上运行，能读到它的文件。

## 测试界面

`plugintest` 的 `Open`、`Act` 和 `Call` 可以按某个人的身份打开和操作界面，并做同样的检查，例子见 [`examples/plugin-screens/main_test.go`](../../examples/plugin-screens/main_test.go)。用 TypeScript 写插件时，类型在 `@mofubot/sdk/ui`，由 Go 的类型生成。

## 协议

其他语言按以下约定实现即可。消息是 [JSON-RPC 2.0](https://www.jsonrpc.org/specification)，通过标准输入输出传输，每条占一行，UTF-8 编码，不超过 32 MB。标准输出只能用于通信，日志写到标准错误。标准输入关闭时应退出。

字段定义以 [`types.go`](types.go) 为准，组件界面的在 [`interface.go`](interface.go) 和 [`ui`](ui/nodes.go)。

| 方向 | 方法 | 作用 |
| --- | --- | --- |
| 到插件 | `initialize` | 第一个请求，携带配置、数据目录、`features`（MofuBot 有的能力）和 `granted`（可以用的权限），20 秒内返回提供的能力。有 `migrate_from` 时要先更新数据格式，时限是 5 分钟 |
| 到插件 | `tool/call`、`command/run` | 返回 `{"text": "…", "image": "data:image/png;base64,…", "file": {"name": "report.csv", "data": "data:text/csv;base64,…"}}`，图片的 data URL 不超过 4 MB，文件的原始内容不超过 10 MB，太大、格式不对或当前渠道不支持发文件时使用者会看到没有发出来 |
| 到插件 | `page/open`、`page/act` | 只发给声明了页面的插件，返回整个页面 |
| 到插件 | `ui/open`、`ui/act` | 只发给声明了 `ui` 的插件，前者返回整棵组件树，后者返回要改的地方 |
| 到插件 | `app/call` | 独立前端发来的请求，带着 `viewer`、`method` 和 `params`，结果原样交回网页 |
| 到插件 | `ui/close`（通知） | 界面关掉了 |
| 到插件 | `hook/before`、`hook/context`、`hook/after` | 只发给声明了对应钩子的插件 |
| 到插件 | `state/snapshot`、`hook/decide`、`hook/voice` | 角色状态快照、发言前行为建议与语音合成前演绎建议（300ms 超时） |
| 到插件 | `hook/message`、`hook/member`、`hook/press` | 只发给声明了对应钩子并且有权限的插件，见[聊天平台](#聊天平台) |
| 到插件 | `event/deliver`、`schedule/fire`、`service/call` | 异步事件投递（不阻塞对话）、宿主持久化定时任务触发与跨插件服务调用 |
| 到插件 | `health/check` | 只发给在能力里写了 `health` 的插件，返回 `[{"name": "…", "ok": false, "note": "…"}]` |
| 到插件 | `model/generate`、`model/embed` | 只发给提供模型来源的插件 |
| 到 MofuBot | `model/delta`（通知） | `model/generate` 期间的流式增量，用 `stream` 对应到请求 |
| 到 MofuBot | `host/generate` | 用后台配置的“判断与整理”模型完成一次调用 |
| 到 MofuBot | `host/search` | 检索网站的公开内容 |
| 到 MofuBot | `host/render` | 把 HTML 渲染成图片，返回 `{"image": "data:image/jpeg;base64,…"}`，后台没有配置浏览器时返回错误 |
| 到 MofuBot | `host/state.publish`、`host/state.query` | 发布自己的角色状态快照，或凭 `state.read` 只读查询其他插件的状态 |
| 到 MofuBot | `host/mood.get`、`host/mood.nudge` | 凭 `mood.read` 读取动态心情，或凭 `mood.nudge` 提交温和的心情影响建议 |
| 到 MofuBot | `host/event.emit` | 发出插件命名空间事件（`plugin.<自身ID>.<名称>`），宿主按权限异步派发并防止循环触发 |
| 到 MofuBot | `host/schedule.set`、`host/schedule.delete`、`host/schedule.list` | 凭 `schedule` 权限管理持久化定时任务（支持 `once`/`cron`/`interval`、时区、`misfire` 与宿主绑定作用域） |
| 到 MofuBot | `host/notify.send`、`host/notify.subscribe`、`host/notify.unsubscribe`、`host/notify.publish`、`host/notify.optout` | 凭 `notify` 权限向已绑定目标发送定向通知或按主题扇出，统一受安静时段、退订、每日配额与持久化幂等账本约束 |
| 到 MofuBot | `host/service.call` | 凭 `service.call` 或 `service.call:<目标ID>` 调用其他插件公开的服务方法，支持环路检测并在目标停用时返回 `-32020` |
| 到 MofuBot | `host/chat.rooms`、`host/chat.people`、`host/chat.messages`、`host/chat.media` | 凭 `chat.read` 查聊天室、管理员、聊过的话和附件。附件返回 `{"path": "…"}`，一天后删掉 |
| 到 MofuBot | `host/chat.send`、`host/chat.edit`、`host/chat.delete` | 凭 `chat.send` 发消息，修改和删除自己发的 |
| 到 MofuBot | `host/chat.moderate` | 凭 `chat.moderate` 管群。以上几个做不了时返回 `-32021`，平台不答应时返回 `-32022`，文件太大时返回 `-32023` |
| 到 MofuBot | `host/call.hold`、`host/call.release`（通知） | 前者用收到的 `call` 换一个返回以后仍然有效的，最长 30 分钟，返回 `{"call": "…"}`；做完后用后者归还 |
| 到 MofuBot | `storage/get`、`storage/list`、`storage/write` | 读写数据。`scope` 是 `plugin`、`site`、`room`、`user` 或 `persona`，除 `plugin` 外要带上收到的 `scope.call`。`storage/write` 一次最多写 100 条，要么全部写入要么都不写；没有 `value` 表示删除；带 `rev` 时只在没有被改过时才写，否则返回错误码 `-32010` |
| 到 MofuBot | `ui/push` | 更新开着的界面，返回 `{"reached": 2}`。`event` 和 `data` 发给独立前端 |
| 到 MofuBot | `host/link` | 要一个能打开应用的网址，带上 `ui`、`route` 和收到的 `call`，返回 `{"url": "…"}` |
| 双向 | `$/cancel`（通知） | 参数 `{"id": …}`，对方不再需要该请求的结果，仍须应答 |

返回错误时，`error.message` 会作为失败原因交给模型或用户，不要写入密钥。
