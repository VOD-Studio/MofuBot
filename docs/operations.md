# 部署

## 用容器运行

```bash
docker run -d --name mofubot -p 8787:8787 \
  -v mofubot:/data \
  ghcr.io/vod-studio/mofubot:latest
```

`latest` 是最新版本。正式部署建议固定版本号，例如 `ghcr.io/vod-studio/mofubot:0.1.21`，各版本的变化见[更新日志](../CHANGELOG.md)。镜像目前只有 `linux/amd64`，其他架构在仓库根目录用 `docker build -t mofubot .` 自行构建。

打开 `http://<服务器>:8787/admin/` 进入后台，接着看[第一次打开后台](getting-started.md)。凭据在数据卷的 `/data/admin-token` 里，也可以用环境变量指定。对外提供时放在支持 HTTPS 的反向代理后面。

## 配置

| 环境变量 | 说明 |
| --- | --- |
| `MOFUBOT_ADDR` | 监听地址，默认 `:8787` |
| `MOFUBOT_DATA_DIR` | 数据目录，默认 `data`，镜像内为 `/data` |
| `MOFUBOT_ADMIN_TOKEN` | 后台凭据，至少 16 个字符；留空时生成并写入数据目录的 `admin-token` |
| `MOFUBOT_SECRET_KEY` | 加密第三方密钥用的 64 位十六进制字符；留空时生成并写入 `secret-key` |
| `MOFUBOT_PUBLIC_URL` | 别人打开 MofuBot 用的网址，例如 `https://bot.example.com`。设置后，聊天平台上的人才能[打开插件的应用](plugins.md#每个人自己的应用)；只用网站的聊天窗口时不需要 |
| `MOFUBOT_PLUGIN_MEMORY` | 一个插件最多占用多少内存，以 MB 为单位，默认 `1024`，`0` 表示不限。超过时插件会停下并重启，日志里写明原因。只在 Linux 上有效 |
| `MOFUBOT_STICKER_KIT` | 默认使用的在线表情套组，留空时只用自带的和上传的 |
| `MOFUBOT_COVER_URL` | 一起部署的[翻唱服务](../cover/README.md)的地址，例如 `http://mofubot-cover:8790/v1`；第一次连上时自动加进“能力 → 模型”，之后在后台管理，删掉后不会再加 |
| `MOFUBOT_PLUGIN_BUNDLE` | 自带插件所在的文件夹，镜像内已经设置，一般不用改 |
| `MOFUBOT_PRICE_TABLE` | 模型价目表的地址，默认每天从 GitHub 下载一次公开价目表；访问不到时可以换成镜像，设为 `off` 时不查价格 |
| `MOFUBOT_SITES` | 预先约定的站点密钥，格式 `名称=密钥`，多个用逗号分隔 |
| `MOFUBOT_TRUST_PROXY` | 设为 `1` 时采用反向代理写入的客户端地址，只在服务不能被直接访问时开启 |

## 后台的语言

后台有中文、英文和日文，默认跟随浏览器，可以在登录页或导航底部切换，选择保存在当前浏览器。运行日志、网站登记的功能名称、插件说明和机器人的资料保持原文，不影响 MofuBot 用什么语言说话。

增加一种语言时，在 `web/src/admin/shared/i18n/i18n.ts` 登记，并按现有文件的格式在 `web/src/admin/shared/i18n/locales/` 添加译文。

## 从网站后台直接登录

网站的服务端持有 `MOFUBOT_ADMIN_TOKEN` 时，可以把已登录的管理员直接带进 MofuBot 后台，凭据不会经过浏览器：

1. 服务端确认当前用户有权管理后，用凭据请求 `POST /v1/admin/logins`，得到 1 分钟内有效的一次性 `code`。
2. 让浏览器打开 `<MofuBot 地址>/admin/#login=<code>`，后台用它换取 8 小时的会话。

第 1 步要等服务端来回一次。不想让新标签页空着时，可以在点击时先打开 `<MofuBot 地址>/admin/#login=wait`，后台会马上开始加载；拿到登录码后，再把这个标签页的地址换成带 `code` 的，页面不会重新加载。最多等 30 秒。

进入后台的人可以管理全部接入网站，只给最高权限的管理员开放。
