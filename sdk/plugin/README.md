# 编写插件

插件是由 MofuBot 启动的独立程序，可以提供工具、命令、钩子、模型来源和后台页面。它崩溃时不影响 MofuBot，会自动重启；连续失败 5 次后停止，等管理员处理。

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
- `min_mofubot` 是能运行它的最低 MofuBot 版本，低于它时装不了。
- 配置项的 `help` 收在标题旁的问号里，不看就会填错的提醒写在 `note`，它一直显示。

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
- 每个版本可以写 `min_mofubot`。`name`、`icon`、`network`、`pages` 等与 `plugin.json` 相同。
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
| 模型来源 | 出现在后台“能力 → 模型”的来源种类中，支持流式输出、工具调用与内容检索用的文本向量 |

钩子超过 5 秒没有结果会被跳过，工具和命令的上限是 2 分钟。插件能看到用户在该网站的标识、名称和对话内容，拿不到登录凭据。保存个人数据时用 `speaker` 区分：`owner` 在聊天室里是整个聊天室。

## 后台页面

在 `plugin.json` 的 `pages` 里声明页面，启用后出现在后台侧栏：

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

每一块可以有图片、标题、文字、数字、进度条、列表、表单和按钮。`lang` 是后台正在用的语言，文字按它写好再返回。点按钮时调用 `page/act`，带上 `action`、`value` 和这一块表单里填的内容，返回更新后的整个页面；`notice` 是执行后的一句提示，`confirm` 会先问一遍再执行。`refresh` 让页面定时重新索取，最短 5 秒。页面只有后台管理员能打开。完整示例见 [`plugins/checkin/page.go`](../../plugins/checkin/page.go)。

## 协议

其他语言按以下约定实现即可。消息是 [JSON-RPC 2.0](https://www.jsonrpc.org/specification)，通过标准输入输出传输，每条占一行，UTF-8 编码，不超过 32 MB。标准输出只能用于通信，日志写到标准错误。标准输入关闭时应退出。

字段定义以 [`types.go`](types.go) 为准。

| 方向 | 方法 | 作用 |
| --- | --- | --- |
| 到插件 | `initialize` | 第一个请求，携带配置与数据目录，20 秒内返回提供的能力 |
| 到插件 | `tool/call`、`command/run` | 返回 `{"text": "…", "image": "data:image/png;base64,…"}`，图片的 data URL 不超过 4 MB，太大或格式不对时使用者会看到没有发出来 |
| 到插件 | `page/open`、`page/act` | 只发给声明了页面的插件，返回整个页面 |
| 到插件 | `hook/before`、`hook/context`、`hook/after` | 只发给声明了对应钩子的插件 |
| 到插件 | `model/generate`、`model/embed` | 只发给提供模型来源的插件 |
| 到 MofuBot | `model/delta`（通知） | `model/generate` 期间的流式增量，用 `stream` 对应到请求 |
| 到 MofuBot | `host/generate` | 用后台配置的“判断与整理”模型完成一次调用 |
| 到 MofuBot | `host/search` | 检索网站的公开内容 |
| 到 MofuBot | `host/render` | 把 HTML 渲染成图片，返回 `{"image": "data:image/jpeg;base64,…"}`，后台没有配置浏览器时返回错误 |
| 双向 | `$/cancel`（通知） | 参数 `{"id": …}`，对方不再需要该请求的结果，仍须应答 |

返回错误时，`error.message` 会作为失败原因交给模型或用户，不要写入密钥。
