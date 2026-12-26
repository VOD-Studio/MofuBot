<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="logo/logo-stacked-dark.svg">
  <img src="logo/logo-stacked.svg" alt="MofuBot" width="240">
</picture>

**The assistant that lives in your website**

It knows your content, gets things done for your users, and chats in group rooms

[![CI](https://github.com/VOD-Studio/MofuBot/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/VOD-Studio/MofuBot/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/VOD-Studio/MofuBot?label=release)](https://github.com/VOD-Studio/MofuBot/releases/latest)
[![Image](https://img.shields.io/badge/ghcr.io-mofubot-2496ED?logo=docker&logoColor=white)](https://github.com/VOD-Studio/MofuBot/pkgs/container/mofubot)
[![License](https://img.shields.io/github/license/VOD-Studio/MofuBot)](LICENSE)

English · [简体中文](README.zh-CN.md)

[Website (Chinese)](https://vod-studio.github.io/MofuBot/) · [Quick start](#quick-start) · [Connect your site](#connect-your-site) · [Documentation](#documentation) · [Changelog](https://vod-studio.github.io/MofuBot/changelog.html) · [Contributing](CONTRIBUTING.md)

</div>

<p align="center"><img src="docs/images/admin.webp" alt="The admin overview: who is on duty, where it works, what it just did, and what needs your attention" width="860"></p>

MofuBot is a self-hosted service that any website can connect to. Your site hands it public content and the functions you want to offer. Visitors can then ask questions on the page, and signed-in users can have it act for them. The same character can also join your site's chat rooms, Telegram, QQ and WeChat.

## Features

| What it does | Details |
| --- | --- |
| **Answers questions about your site** | Uses only the public content your site pushes, and cites its sources |
| **Gets things done for users** | Calls functions your site registers. Your site checks permissions, and important actions need the user's confirmation |
| **Helps run the site** | Asks the site owner for permission to kick people, post notices, start games and more. The owner allows each one on the site and can take it back at any time |
| **Chats in groups** | Decides for itself whether to reply, wait or stay quiet, without being mentioned. Sends voice messages, pictures and stickers |
| **Has a personality** | 16 built-in bots, or generate one from a sentence. It has moods and long-term memory, and keeps a daily journal |
| **Works with the models you choose** | Speaks the OpenAI, Anthropic and Gemini protocols. Paste a key and it finds out what each model is good for, with fallback models if you want them |
| **Fits anywhere on the page** | Float the chat window in a corner, or embed it with the `<mofubot-widget>` element in plain HTML, React, Vue, Svelte, Angular and more |
| **Can be extended** | Web search, MCP servers, external agents, and plugins that add tools, commands and model providers |

## How it works

```mermaid
flowchart LR
  user["User's browser"] <-->|"chat"| bot["MofuBot"]
  site["Your site"] -->|"push public content, register functions<br/>receive and run calls"| bot
  user -->|"sign in, confirm actions"| site
  bot <--> model["The model you choose"]
```

- **Your site opens the connection.** You expose no new endpoints, and MofuBot does not crawl your site. It does not know what you have not pushed, and cannot use what you have not registered.
- **Permissions stay with your site.** Your site issues user identities and checks every call. Confirmations go from the page straight to your site, so MofuBot cannot agree on a user's behalf.
- **You keep the data.** Conversations and memories are stored in SQLite on your own server. Conversation content is sent to the model provider you choose.

## Quick start

You need Docker and an API key for a model provider. The image is `linux/amd64` only for now; on other architectures, [run from source](#run-from-source).

1. Start the service and print the admin token:

   ```bash
   docker run -d --name mofubot -p 8787:8787 -v mofubot:/data ghcr.io/vod-studio/mofubot:latest
   docker cp mofubot:/data/admin-token - | tar xO
   ```

2. Open <http://localhost:8787/admin/> and sign in with the token. Under **Skills → Models**, pick a provider and paste its key. The admin is available in English, Chinese and Japanese.
3. Say hello on the **Bots** page. To put the bot to work, give it a place under **Channels**.

In production, put it behind a reverse proxy with HTTPS and pin a version. See [Deployment](docs/operations.md) and [Backup and upgrades](docs/maintenance.md).

## Connect your site

First add your site under **Channels → Add a place** in the admin to get a site key.

**1. Connect from your server.** Push public content and register the functions you want to offer:

```ts
const bot = new MofuBot({ endpoint, siteKey, identityKey, site, source });
bot.handle(
  { name: "my_orders", title: "My orders", description: "List the current user's orders", risk: "read" },
  (_args, { user }) => orders.listFor(user!.sub),
);
await bot.run(signal);
```

**2. Put the chat window on your page.** Open the site under **Channels**, turn the window on in its settings, then add this line at the end of the page:

```html
<script src="https://bot.example.com/widget.js" data-site="<site ID>" defer></script>
```

**3. Check the integration.** `mofubot check <site name>` tests your site against the protocol item by item.

| Integration | Details |
| --- | --- |
| Go | `go get github.com/VOD-Studio/mofubot/sdk/go` |
| TypeScript | [`sdk/typescript`](sdk/typescript), needs Node.js 22.18+, not on npm yet |
| Any other language | Plain HTTP, as described in the [protocol](protocol/README.md) |

See [Connect a site](docs/integration.md) for user identity and confirmations, and [The chat window](docs/widget.md) for placement and styling.

<p align="center"><img src="docs/images/chat.webp" alt="The chat window asking the user to confirm before placing an order" width="320"></p>

## Documentation

The documentation is currently in Chinese. You can also read and [search it on the website](https://vod-studio.github.io/MofuBot/docs/index.html).

| To do this | Read |
| --- | --- |
| Deploy it and set up the first model | [Deployment](docs/operations.md) · [First time in the console](docs/getting-started.md) |
| Back up, upgrade or move servers | [Backup, upgrades and moving](docs/maintenance.md) |
| Connect a site | [Connect a site](docs/integration.md) · [The chat window](docs/widget.md) · [Protocol](protocol/README.md) |
| Connect QQ, Telegram or WeChat | [Chat platforms](docs/platforms.md) · [Platform API](docs/platform-api.md) |
| Adjust personality, voice and stickers | [Personality and mood](docs/personas.md) · [Voice](docs/voice.md) · [Singing and covers](docs/songs.md) · [Stickers](docs/stickers.md) |
| Have it chat in groups, keep a journal and set reminders | [Chat rooms](docs/rooms.md) · [Memory, journal and reminders](docs/memory.md) |
| Choose models, control costs, use vision and images | [Models](docs/models.md) · [Prices and balances](docs/costs.md) · [Images](docs/images.md) |
| Add web access, MCP servers, agents and plugins | [Web access, files and agents](docs/extensions.md) · [Plugins](docs/plugins.md) · [Writing plugins](sdk/plugin/README.md) |
| Find out why it is silent, offline or costing more | [Troubleshooting](docs/troubleshooting.md) |

## Run from source

You need Go 1.26.10+, Node.js 22.18+ and pnpm.

```bash
make deps build
./bin/mofubot site add plants   # prints the site key once
./bin/mofubot serve             # listens on :8787, keeps data and the admin token in ./data
```

In another terminal, run the example site and check that it is connected:

```bash
MOFUBOT_SITE_KEY=<site key> make example
./bin/mofubot check plants
```

## Contributing

- Ask questions and suggest features in [issues](https://github.com/VOD-Studio/MofuBot/issues). Report security problems [privately](SECURITY.md).
- Read [CONTRIBUTING.md](CONTRIBUTING.md) before changing code, and [AGENTS.md](AGENTS.md) for the code layout and its rules. Both are in Chinese.
- MofuBot is still 0.x, so check the [changelog](https://vod-studio.github.io/MofuBot/changelog.html) before upgrading.

## License

[MIT](LICENSE). Online sticker packs are not part of this repository; read [their authors' terms](docs/stickers.md#在线套组) before using them. The cover service image contains Seed-VC and is distributed under [GPL-3.0](cover/README.md) as a whole.
