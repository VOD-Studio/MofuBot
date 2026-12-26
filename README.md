<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="logo/logo-stacked-dark.svg">
    <img src="logo/logo-stacked.svg" alt="MofuBot" width="220">
  </picture>
</p>

<p align="center"><b>The assistant that lives in your website</b><br>It knows your content, gets things done for your users, and chats and sends stickers in group rooms</p>

<p align="center">
  <a href="https://github.com/VOD-Studio/MofuBot/actions/workflows/ci.yml"><img src="https://github.com/VOD-Studio/MofuBot/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/VOD-Studio/MofuBot/releases/latest"><img src="https://img.shields.io/github/v/release/VOD-Studio/MofuBot" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/VOD-Studio/MofuBot" alt="License"></a>
</p>

<p align="center">English · <a href="README.zh-CN.md">简体中文</a></p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/integration.md">Connect a site</a> ·
  <a href="protocol/README.md">Protocol</a> ·
  <a href="sdk/plugin/README.md">Write a plugin</a>
</p>

<p align="center"><img src="docs/images/admin.webp" alt="The Chat rooms page in the admin: its groups on the left, the conversation in the middle, and how much it talks in this group on the right" width="860"></p>

## What it does

- **Answers questions about your site** using only the public content your site pushes to it, with sources.
- **Gets things done for users** by calling functions your site registers. Your site checks permissions, and important actions need the user's confirmation first.
- **Chats in groups** without being mentioned every time. It decides whether to reply, wait or stay quiet, and can send voice messages, pictures and stickers.
- **Has a personality.** Nine personas are built in, and one sentence is enough to generate another. It remembers past conversations and keeps a daily journal.
- **Works with the models you choose.** Paste a key and it finds out what each model is good for. Thinking effort, fallback models and prices are configurable.
- **Can be extended** with web search, MCP servers, external agents, and plugins that add tools, commands and model providers.

## Quick start

Start it with Docker. Data is kept in the `mofubot` volume, and the image is `linux/amd64` only:

```bash
docker run -d --name mofubot -p 8787:8787 -v mofubot:/data ghcr.io/vod-studio/mofubot:latest
docker cp mofubot:/data/admin-token - | tar xO   # print the admin token
```

Open `http://localhost:8787/admin/` and sign in with the token. Pick a provider and paste its key on the Models page, then add your site on the Websites page to get a site key. The admin is available in English, Chinese and Japanese.

### Run from source

You need Go 1.26.10+, Node.js 22.18+ and pnpm.

```bash
make deps build
./bin/mofubot site add plants   # prints the site key once
./bin/mofubot serve             # listens on :8787, keeps data in ./data
```

The admin token is in `data/admin-token`. In another terminal, run the example site and check that it is connected correctly:

```bash
MOFUBOT_SITE_KEY=<site key> make example
./bin/mofubot check plants
```

## Connect your site

Your site connects to MofuBot, never the other way round. MofuBot does not crawl sites and has no code for any particular one: it does not know what you have not pushed, and cannot use what you have not registered.

```ts
const bot = new MofuBot({ endpoint, siteKey, identityKey, site, source });
bot.handle(
  { name: "my_orders", title: "My orders", description: "List the current user's orders", risk: "read" },
  (_args, { user }) => orders.listFor(user!.sub),
);
await bot.run(signal);
```

There is an equivalent Go SDK, and any other language can use plain HTTP. The chat window takes one script tag at the end of the page. You can also place it anywhere on the page with the `<mofubot-widget>` element. See [Connect a site](docs/integration.md).

<p align="center"><img src="docs/images/chat.webp" alt="The chat window asking the user to confirm before placing an order" width="320"></p>

## Documentation

The documentation is currently in Chinese.

| Document | Contents |
| --- | --- |
| [Connect a site](docs/integration.md) | SDKs, chat window, extra reference material |
| [Models](docs/models.md) | Automatic assignment, thinking effort, prices, vision, image generation and voice |
| [Personas, memory and stickers](docs/personas.md) | Built-in personas, character cards, long-term memory, sticker sources and licences |
| [Chat rooms, journal, reminders and to-dos](docs/rooms.md) | When it speaks, acting for users, group memory, the journal |
| [Other chat platforms](docs/platforms.md) | The same persona on Telegram, QQ and WeChat, account linking, the public API |
| [Web access, files, MCP, agents and plugins](docs/extensions.md) | Search providers, reading pages, screenshots, permissions, the plugin market |
| [Deployment and maintenance](docs/operations.md) | Environment variables, single sign-on, backups and troubleshooting |
| [Protocol](protocol/README.md) | Every request and event |

## Development

`make help` lists all commands and `make ci` runs every check. See [CONTRIBUTING.md](CONTRIBUTING.md) for pull requests, releases and repository settings, and [AGENTS.md](AGENTS.md) for the code layout and its rules. Report security issues privately as described in [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE). Online sticker packs such as Dafeiyu are not part of this repository; read [their authors' terms](docs/personas.md#在线套组) before using them.
