<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="logo/logo-stacked-dark.svg">
    <img src="logo/logo-stacked.svg" alt="MofuBot" width="220">
  </picture>
</p>

<p align="center"><b>住进你网站里的智能助手</b><br>懂你网站的内容，能替用户办事，也会在群里聊天、发表情</p>

<p align="center">
  <a href="https://github.com/VOD-Studio/MofuBot/actions/workflows/ci.yml"><img src="https://github.com/VOD-Studio/MofuBot/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/VOD-Studio/MofuBot/releases/latest"><img src="https://img.shields.io/github/v/release/VOD-Studio/MofuBot" alt="最新版本"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/VOD-Studio/MofuBot" alt="许可证"></a>
</p>

<p align="center"><a href="README.md">English</a> · 简体中文</p>

<p align="center">
  <a href="#快速开始">快速开始</a> ·
  <a href="docs/integration.md">接入网站</a> ·
  <a href="protocol/README.md">接入协议</a> ·
  <a href="sdk/plugin/README.md">写插件</a>
</p>

<p align="center"><img src="docs/images/admin.webp" alt="后台的聊天室页面：左边是它所在的群，中间是对话，右边调整它在这个群里说多少" width="860"></p>

## 它能做什么

- **回答站内问题**：只根据网站推送的公开内容回答，并附上出处。
- **替用户办事**：调用网站登记的功能，权限由网站校验，重要操作先请本人确认。
- **在群里聊天**：不用每次 @ 它，会判断该接话、再等等还是不说，也会发语音、图片和表情。
- **有自己的性格**：内置九个人设，可以一句话生成新的；记得聊过的事，每天写日记。
- **模型随便换**：粘贴密钥就能用，自动试出每个模型适合做什么，可以设置思考强度、备用模型和价格。
- **继续扩展**：联网搜索、MCP 服务、外部智能体，以及能增加工具、命令和模型来源的插件。

## 快速开始

用 Docker 启动，数据保存在 `mofubot` 卷里（镜像只有 `linux/amd64`）：

```bash
docker run -d --name mofubot -p 8787:8787 -v mofubot:/data ghcr.io/vod-studio/mofubot:latest
docker cp mofubot:/data/admin-token - | tar xO   # 查看后台凭据
```

打开 `http://localhost:8787/admin/`，用凭据进入，在“模型”页选择服务商并粘贴密钥。然后在“网站”页添加你的网站，拿到站点密钥。

### 从源码运行

需要 Go 1.26.10+、Node.js 22.18+ 和 pnpm。

```bash
make deps build
./bin/mofubot site add plants   # 输出站点密钥，只显示一次
./bin/mofubot serve             # 默认监听 :8787，数据保存在 ./data
```

后台凭据在 `data/admin-token` 里。另开一个终端运行示例网站，再检查它是否正确接入：

```bash
MOFUBOT_SITE_KEY=<站点密钥> make example
./bin/mofubot check plants
```

## 接入你的网站

网站主动连接 MofuBot。MofuBot 不抓取网站，也不为任何网站写专用代码：没有推送的内容它不知道，没有登记的功能它用不了。

```ts
const bot = new MofuBot({ endpoint, siteKey, identityKey, site, source });
bot.handle(
  { name: "my_orders", title: "我的订单", description: "列出当前用户的订单", risk: "read" },
  (_args, { user }) => orders.listFor(user!.sub),
);
await bot.run(signal);
```

Go 有同样的 SDK，其他语言直接发 HTTP 请求。嵌入聊天窗口只需要在页面末尾加一行脚本，也可以用 `<mofubot-widget>` 标签放在页面里的任意位置，见[接入网站](docs/integration.md)。

<p align="center"><img src="docs/images/chat.webp" alt="聊天窗口：下单前先请用户确认" width="320"></p>

## 文档

| 文档 | 内容 |
| --- | --- |
| [接入网站](docs/integration.md) | SDK、聊天窗口、补充资料 |
| [模型](docs/models.md) | 自动分配、思考强度、价格、看图画图与语音 |
| [人设、记忆与表情包](docs/personas.md) | 内置人设、角色卡、长期记忆、表情来源与许可 |
| [聊天室、日记、提醒与待办](docs/rooms.md) | 什么时候开口、代办、群里的记忆、写日记 |
| [其他聊天平台](docs/platforms.md) | 在 Telegram、QQ 和微信上用同一个人设、绑定账号、对外接口 |
| [联网、文件、MCP、外部智能体与插件](docs/extensions.md) | 搜索服务、读网页、截图、权限、插件市场 |
| [部署与维护](docs/operations.md) | 环境变量、单点登录、备份与排查 |
| [接入协议](protocol/README.md) | 全部请求与事件 |

## 开发

`make help` 查看全部命令，`make ci` 运行完整检查。提交、发版与仓库设置见 [CONTRIBUTING.md](CONTRIBUTING.md)，目录职责与约束见 [AGENTS.md](AGENTS.md)。安全问题请按 [SECURITY.md](SECURITY.md) 私下报告。

## 许可证

[MIT](LICENSE)。大肥鱼原版表情等在线套组不在本仓库里，使用前先看[作者的许可](docs/personas.md#在线套组)。
