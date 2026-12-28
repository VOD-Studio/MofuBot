# 部署

## 用容器运行

```bash
docker run -d --name mofubot -p 8787:8787 \
  -v mofubot:/data \
  ghcr.io/vod-studio/mofubot:latest
```

`latest` 是最新版本，也会随发版同步更新次版本浮动标签（例如 `0.2`；1.0 之后同步主版本标签）。正式部署建议固定版本号（例如 `ghcr.io/vod-studio/mofubot:0.2.31`）或固定到次版本标签。镜像提供 `linux/amd64` 与 `linux/arm64`，其他架构在仓库根目录用 `docker build -t mofubot .` 自行构建。

打开 `http://<服务器>:8787/admin/` 进入后台，接着看[第一次打开后台](admin/getting-started.md)。凭据在数据卷的 `/data/admin-token` 里，也可以用环境变量指定。对外提供时放在支持 HTTPS 的反向代理后面。

### 用 Docker Compose 运行（含可选的一键更新器）

```yaml
services:
  mofubot:
    image: ghcr.io/vod-studio/mofubot:latest
    container_name: mofubot
    restart: unless-stopped
    stop_grace_period: 15s
    ports:
      - "8787:8787"
    labels:
      com.mofubot.role: server
      io.containers.autoupdate: registry
    environment:
      # 启用下面的 updater 服务时取消注释：
      # MOFUBOT_UPDATER_URL: http://mofubot-updater:8791
      # MOFUBOT_UPDATER_TOKEN: ${MOFUBOT_UPDATER_TOKEN}
      TZ: Asia/Shanghai
    volumes:
      - mofubot:/data

  # 可选：在“系统 → 维护”里直接点击更新。只把 docker.sock 挂在这个隔离的辅助容器里，主服务不接触宿主机容器接口。
  updater:
    profiles: [updater]
    image: ghcr.io/vod-studio/mofubot:latest
    container_name: mofubot-updater
    restart: unless-stopped
    user: "0:0"
    command: ["updater"]
    environment:
      MOFUBOT_UPDATER_TOKEN: ${MOFUBOT_UPDATER_TOKEN:?请设置至少 16 位随机凭据}
      # 镜像自带的健康检查靠这类更新器专属变量识别更新器容器，至少保留一个
      MOFUBOT_UPDATER_CONTAINER: mofubot
      MOFUBOT_UPDATER_HEALTH_URL: http://mofubot:8787/healthz
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock

volumes:
  mofubot:
```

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
| `MOFUBOT_RELEASES_URL` | 检查新版本的发布列表地址，默认每 6 小时查询一次 GitHub Releases；访问不到时可以换成镜像或自定义 JSON，设为 `off` 时不检查更新 |
| `MOFUBOT_UPDATER_URL` | 可选的外部更新器地址（例如 `http://mofubot-updater:8791`）。配置后后台“系统 → 维护”会出现一键更新按钮；留空时只展示版本提示与手动命令 |
| `MOFUBOT_UPDATER_TOKEN` | 访问外部更新器时携带的 Bearer 凭据，至少 16 个字符（使用内置 `mofubot updater` 时必填） |
| `MOFUBOT_SITES` | 预先约定的站点密钥，格式 `名称=密钥`，多个用逗号分隔 |
| `MOFUBOT_TRUST_PROXY` | 设为 `1` 时采用反向代理写入的客户端地址，只在服务不能被直接访问时开启 |

## 后台的语言

后台有中文、英文和日文，默认跟随浏览器，可以在登录页或导航底部切换，选择保存在当前浏览器。运行日志、网站登记的功能名称、插件说明和机器人的资料保持原文，不影响 MofuBot 用什么语言说话。

增加一种语言时，在 `web/src/admin/shared/i18n/i18n.ts` 登记，并按现有文件的格式在 `web/src/admin/shared/i18n/locales/` 添加译文。

## 后台的外观

在“系统”的“外观”里换：选一套风格，再改主色、浅色和深色的底色、色块的浓淡、圆角、字体、背景、图标和动画。改的时候整个后台当场跟着变，保存之前只有自己看得到。调好的外观能导出成文件，拿到别的 MofuBot 导入。它和各个网站的聊天窗口是分开的，聊天窗口见[放上聊天窗口](widget.md#外观)。

插件的应用、插件自带的网页跟随这里的颜色、字体和圆角，不带自己写的样式。插件自己定了颜色的地方不变。

同一页的“自己写样式”能写 CSS，也能用 `@apply` 写 Tailwind CSS 的类。用 `::part(名称)` 选中一个部位：

| 名称 | 部位 |
| --- | --- |
| `nav` | 侧栏，手机上是底部的导航 |
| `page`、`title`、`tabs` | 右边的整块内容；页面的标题；标题旁边的栏目 |
| `card`、`dialog` | 一块内容；弹窗 |
| `button`、`button-primary` | 所有按钮；主要的按钮 |
| `field`、`segment` | 输入框；几选一的滑块 |

```css
::part(button-primary) {
  @apply rounded-full;
}
```

这些名称以后只加不改，其他类名随时会变。除了 Tailwind 自带的颜色，还能用跟随外观的 `main`、`accent`、`page`、`card`、`ink`、`muted`，例如 `bg-card`。图片只能用相对地址或 `data:` 图片，也不能用 `@import`。登录页也用这份样式，不登录就能读到，不要写不想公开的内容。

写坏了先刷新页面，没保存的都会还原。已经保存的，在后台地址后面加上 `?plain` 打开，例如 `https://bot.example.com/admin/?plain`，会是默认的样子，改好保存即可。

## 从网站后台直接登录

网站的服务端持有 `MOFUBOT_ADMIN_TOKEN` 时，可以把已登录的管理员直接带进 MofuBot 后台，凭据不会经过浏览器：

1. 服务端确认当前用户有权管理后，用凭据请求 `POST /v1/admin/logins`，得到 1 分钟内有效的一次性 `code`。
2. 让浏览器打开 `<MofuBot 地址>/admin/#login=<code>`，后台用它换取 8 小时的会话。

第 1 步要等服务端来回一次。不想让新标签页空着时，可以在点击时先打开 `<MofuBot 地址>/admin/#login=wait`，后台会马上开始加载；拿到登录码后，再把这个标签页的地址换成带 `code` 的，页面不会重新加载。最多等 30 秒。

进入后台的人可以管理全部接入网站，只给最高权限的管理员开放。
