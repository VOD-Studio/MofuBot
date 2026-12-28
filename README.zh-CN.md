<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="logo/logo-stacked-dark.svg">
  <img src="logo/logo-stacked.svg" alt="MofuBot" width="240">
</picture>

**住进你网站里的智能助手**

懂网站的内容，能替用户办事，也会在群里聊天、发表情

[![CI](https://github.com/VOD-Studio/MofuBot/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/VOD-Studio/MofuBot/actions/workflows/ci.yml)
[![最新版本](https://img.shields.io/github/v/release/VOD-Studio/MofuBot?label=release)](https://github.com/VOD-Studio/MofuBot/releases/latest)
[![镜像](https://img.shields.io/badge/ghcr.io-mofubot-2496ED?logo=docker&logoColor=white)](https://github.com/VOD-Studio/MofuBot/pkgs/container/mofubot)
[![许可证](https://img.shields.io/github/license/VOD-Studio/MofuBot)](LICENSE)

[English](README.md) · 简体中文

[官网](https://mofubot.xunrua.top/) · [快速开始](#快速开始) · [接入网站](#接入你的网站) · [文档](#文档) · [更新日志](https://mofubot.xunrua.top/changelog) · [参与开发](CONTRIBUTING.md)

</div>

<p align="center"><img src="docs/images/admin.webp" alt="后台的概览：现在是谁在上班、都在哪些地方、刚才做了什么，以及等你处理的事" width="860"></p>

MofuBot 是一个自己部署的服务，任何网站都能接入。网站把公开内容和愿意开放的功能交给它，访客就能在页面里提问，登录用户还能让它代为操作。同一个角色也可以住进网站的聊天室，以及 Telegram、QQ 和微信。

## 功能

| 能做什么 | 说明 |
| --- | --- |
| **回答站内问题** | 只根据网站推送的公开内容回答，并附上出处 |
| **替用户办事** | 调用网站登记的功能，权限由网站校验，重要操作先请本人确认 |
| **在群里聊天** | 不用每次 @ 它，自己判断该接话、再等等还是不说；会发语音、图片和表情 |
| **有自己的性格** | 自带 16 个机器人，也能用一句话生成新的；有心情、长期记忆，每天写日记 |
| **模型随便换** | 支持 OpenAI、Anthropic、Gemini 协议；粘贴密钥后自动试出每个模型适合做什么，可设备用模型 |
| **放在任意位置** | 聊天窗口可以悬浮在角落，也可以用 `<mofubot-widget>` 标签嵌进页面，在 React、Vue、Svelte、Angular 等框架里都能用 |
| **继续扩展** | 联网搜索、MCP 服务、智能体，以及能增加工具、命令和模型来源的插件 |

## 工作方式

```mermaid
flowchart LR
  user["用户的浏览器"] <-->|"聊天"| bot["MofuBot"]
  site["你的网站"] -->|"推送公开内容、登记功能<br/>领取并执行调用"| bot
  user -->|"登录、确认操作"| site
  bot <--> model["你选的模型"]
```

- **连接由网站发起。** 网站不用对外开放新接口，MofuBot 也不抓取网站。没有推送的内容它不知道，没有登记的功能它用不了。
- **权限留在网站。** 用户身份由网站签发，每次调用由网站校验；确认由页面直接交给网站，MofuBot 不能代替用户同意。
- **数据在你手里。** 对话和记忆存在自己部署的 SQLite 里。对话内容会发给你选用的模型服务。

## 快速开始

需要 Docker 和一个大模型服务的密钥。镜像支持 `linux/amd64` 与 `linux/arm64`，其他架构请[从源码运行](#从源码运行)。

1. 启动服务，并查看后台凭据：

   ```bash
   docker run -d --name mofubot -p 8787:8787 -v mofubot:/data ghcr.io/vod-studio/mofubot:latest
   docker cp mofubot:/data/admin-token - | tar xO
   ```

2. 打开 <http://localhost:8787/admin/>，用凭据进入，在“能力 → 模型”里选择服务商并粘贴密钥。
3. 在“机器人”页右边和它试聊；要让它上班，在“渠道”里给它加一个地方。

正式使用时放在支持 HTTPS 的反向代理后面，并固定版本号，见[部署](docs/operations.md)和[备份与升级](docs/admin/maintenance.md)。

## 接入你的网站

先在后台“渠道 → 加一个地方”里添加网站，拿到站点密钥。

**1. 在服务端连接。** 推送公开内容，登记愿意开放的功能：

```ts
const bot = new MofuBot({ endpoint, siteKey, identityKey, site, source });
bot.handle(
  { name: "my_orders", title: "我的订单", description: "列出当前用户的订单", risk: "read" },
  (_args, { user }) => orders.listFor(user!.sub),
);
await bot.run(signal);
```

**2. 在页面里放上聊天窗口。** 在后台“渠道”里网站的“设置”打开“在网站上显示”，再把这一行放到页面末尾：

```html
<script src="https://bot.example.com/widget.js" data-site="<站点 ID>" defer></script>
```

**3. 检查是否接对。** `mofubot check <网站名称>` 会逐项检查网站是否符合协议。

| 接入方式 | 说明 |
| --- | --- |
| Go | `go get github.com/VOD-Studio/mofubot/sdk/go` |
| TypeScript | [`sdk/typescript`](sdk/typescript)，需要 Node.js 22.18+，还没有发布到 npm |
| 其他语言 | 按[接入协议](protocol/README.md)直接发 HTTP 请求 |

登录身份和操作确认见[接入网站](docs/development/integration.md)，窗口外观见[放上聊天窗口](docs/widget.md)。

<p align="center"><img src="docs/images/chat.webp" alt="聊天窗口：下单前先请用户确认" width="320"></p>

## 文档

也可以在[官网上阅读和搜索](https://mofubot.xunrua.top/docs/)。

| 想做什么 | 看这里 |
| --- | --- |
| 部署，配好第一个模型 | [部署](docs/operations.md) · [第一次打开后台](docs/admin/getting-started.md) |
| 备份、升级、换服务器 | [备份、升级与搬家](docs/admin/maintenance.md) |
| 把网站接进来 | [接入网站](docs/development/integration.md) · [放上聊天窗口](docs/widget.md) · [接入协议](protocol/README.md) |
| 接入 QQ、Telegram、微信 | [接入聊天平台](docs/channels/platforms.md) · [对外接口](docs/development/platform-api.md) |
| 调整性格、声音和表情 | [性格与心情](docs/bot/personas.md) · [声音](docs/bot/voice.md) · [唱歌与翻唱](docs/bot/songs.md) · [表情包](docs/bot/stickers.md) |
| 让它在群里聊天、写日记、提醒 | [聊天室](docs/bot/rooms.md) · [记忆、日记与提醒](docs/bot/memory.md) |
| 选模型、控制费用、看图画图 | [选模型](docs/capabilities/models.md) · [价格与余额](docs/capabilities/costs.md) · [看图与画图](docs/capabilities/images.md) |
| 联网、MCP、智能体和插件 | [联网、文件与智能体](docs/capabilities/extensions.md) · [插件](docs/plugins.md) · [官方扩展](https://github.com/VOD-Studio/MofuBot-Plugins) · [写插件](sdk/plugin/README.md) |
| 它不回话、连不上、花费变多 | [常见问题](docs/admin/troubleshooting.md) |

## 从源码运行

需要 Go 1.26.12+、Node.js 22.18+ 和 pnpm。

```bash
make deps build
./bin/mofubot site add plants   # 输出站点密钥，只显示一次
./bin/mofubot serve             # 默认监听 :8787，数据和后台凭据在 ./data
```

另开一个终端，运行示例网站并检查接入：

```bash
MOFUBOT_SITE_KEY=<站点密钥> make example
./bin/mofubot check plants
```

## 参与

- 提问和建议请开[议题](https://github.com/VOD-Studio/MofuBot/issues)，安全问题请[私下报告](SECURITY.md)。
- 改代码前先看[参与开发](CONTRIBUTING.md)，目录职责与约束见 [AGENTS.md](AGENTS.md)。
- 项目还在 0.x 阶段，升级前请看[更新日志](https://mofubot.xunrua.top/changelog)。

## 许可证

[MIT](LICENSE)。在线表情套组不在本仓库里，使用前先看[作者的许可](docs/bot/stickers.md#在线套组)；翻唱服务的镜像含有 Seed-VC，整体按 [GPL-3.0](cover/README.md) 分发。
