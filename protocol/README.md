# 接入协议 v1

网站通过 HTTP 接入 MofuBot，全部请求由网站发起，网站不需要新开公网端口。字段的完整定义见 [`protocol.go`](protocol.go)。

## 认证与错误

每个请求带上站点密钥：`Authorization: Bearer mofu_sk_…`。密钥只能放在网站服务端。

请求与响应都是 JSON。失败时返回非 2xx 状态码和以下正文：

```json
{ "error": { "code": "invalid_request", "message": "…" } }
```

网站应忽略不认识的字段和事件类型。主版本不同时登记会失败。

## 连接流程

1. `PUT /v1/site` 登记网站信息，返回 `site_id`。
2. `PUT /v1/site/functions` 登记功能，整体替换旧清单。
3. `POST /v1/site/documents/manifest` 核对内容，再用 `PUT /v1/site/documents` 推送返回的 `missing`。
4. 循环调用 `POST /v1/site/events` 领取事件。请求失败时退避重试，并从第 1 步重新开始。

## 登记网站

`PUT /v1/site`

```json
{
  "protocol_version": 1,
  "name": "半亩植物店",
  "url": "https://plants.example",
  "origins": ["https://plants.example"],
  "identity_keys": [{ "id": "k1", "public_key": "<32 字节 Ed25519 公钥的 base64>" }]
}
```

`origins` 决定哪些页面可以嵌入聊天窗口。`identity_keys` 只含公钥，用于校验网站签发的用户身份。

## 内容

推送的内容会被当作对所有人公开。草稿、订单、私信等数据不要推送，改为登记查询功能。

| 接口 | 作用 |
| --- | --- |
| `PUT /v1/site/documents` | 新增或覆盖，每次最多 100 份 |
| `POST /v1/site/documents/delete` | 按 `ids` 删除，不存在的会忽略 |
| `POST /v1/site/documents/manifest` | 提交全部公开内容的 `id` 与 `revision`，返回需要重新推送的 `missing`，并删除清单之外的内容 |

`url` 是内容所在页面，可以写完整地址，也可以写以 `/` 开头的站内路径。

`revision` 在内容变化时必须变化，可以用更新时间或内容哈希。清单为空会删除全部内容，必须同时设置 `allow_empty: true`。

内容发布、修改或下架时立即推送，另外每天核对一次清单，补上遗漏的变更。

### 版本更新

网站有更新日志时，可以把已经上线的版本登记给 MofuBot。有人问起网站更新了什么时，它会照着回答：

```json
{
  "releases": [
    {
      "version": "1.2.0",
      "published_at": "2026-01-01T00:00:00Z",
      "url": "/changelog",
      "sections": [{ "title": "新增", "changes": ["可以按光照筛选植物"] }]
    }
  ]
}
```

`PUT /v1/site/releases` 整体替换旧的，最多 50 个版本，每个版本 1-200 条变化，每条最多 500 字。

- 只登记已经上线的版本。还在部署的先不要提交，否则会提前说出去。
- `published_at` 决定先后，最新的排在前面。
- 文字可能原样发到群里，不要带 Markdown、提交编号和内部信息。

## 功能

```json
{
  "name": "place_order",
  "title": "下单",
  "description": "为当前用户下单并扣减库存",
  "parameters": { "type": "object", "properties": { "sku": { "type": "string" } }, "required": ["sku"] },
  "risk": "confirm",
  "target": "server"
}
```

| `risk` | 含义 |
| --- | --- |
| `read` | 只读，直接执行 |
| `write` | 会修改数据但影响有限，执行后告知用户。本轮读过别人写的内容（文章、评论、网页等）时，MofuBot 会先请用户同意 |
| `confirm` | 网站必须先取得用户本人确认 |

`target` 为 `server` 时由网站服务端执行；为 `page` 时由聊天窗口所在页面执行，适合跳转、播放等操作。`public: true` 允许未登录访客使用，只能用于 `read` 或页面功能。`admin: true` 的功能只提供给身份中 `admin` 为真的用户，它只影响可见范围，不代替权限校验。

### 以 MofuBot 的账号发布

`own: true` 的功能以 MofuBot 自己的账号执行，例如发布它的动态、日记和文章，`risk` 必须为 `write`。MofuBot 在自己写日记、发动态时调用，网站管理员也可以在对话中要求它发布，其他用户不能。

这类调用没有 `identity`，`own` 为真，`images` 是它为这次发布画的图（data URL）。网站应检查这个账号是否仍然可用，并让结果带上新内容的地址。`keywords` 含“日记”或“动态”的功能会优先用于对应的场合。

不要登记修改密码、读取密钥、恢复数据库这类功能。

## 用户身份

网站为当前登录用户签发 EdDSA（Ed25519）JWT，交给页面中的聊天窗口：

- 头部：`{"alg":"EdDSA","typ":"JWT","kid":"k1"}`
- 载荷：`aud` 固定为 `mofubot`，另含 `sub`、`name`、`jti`、`iat`、`exp`，可选 `avatar`、`admin`
- 有效期最长 15 分钟

MofuBot 用公钥校验，并在调用时把令牌原样交还网站。网站必须重新校验签名和有效期，再按 `sub` 或 `jti` 找到用户，用自己的权限规则决定是否执行。

用户退出登录、修改密码或被停用后，网站除了让 `jti` 在本站失效，还应调用 `POST /v1/site/identities/revoke`，正文 `{"token_ids": ["<jti>"]}`，每次最多 1000 个。MofuBot 会立即拒绝这些令牌；不调用时，它们在过期前仍可读取该用户的对话。

## 事件与调用

`POST /v1/site/events`，正文 `{"wait_seconds": 25, "max": 10}`。没有事件时服务端最多等待 30 秒再返回空列表。

```json
{
  "events": [
    {
      "type": "call",
      "call": {
        "id": "call_1",
        "function": "place_order",
        "arguments": { "sku": "snake" },
        "identity": "<用户身份令牌，访客为空>",
        "expires_at": "2026-01-01T00:01:00Z"
      }
    }
  ]
}
```

每个事件只投递一次。执行后把结果提交到 `POST /v1/site/calls/{id}/result`：

```json
{ "status": "ok", "content": { "order_id": "42" } }
```

```json
{ "status": "error", "error": { "code": "out_of_stock", "message": "库存不足" } }
```

`content` 会交给模型阅读，不要包含当前用户无权查看的数据。其中名为 `url`、`link`、`href` 或以 `_url` 结尾的字段可以写站内路径，MofuBot 会按网站地址补成完整链接。

## 用户确认

`risk` 为 `confirm` 的功能分两步完成：

1. 网站收到调用后保存参数但不执行，返回 `confirmation_required` 和确认内容。
2. 聊天窗口显示确认卡片，用户点击后由页面直接请求网站，请求带网站自己的登录状态。网站执行保存下来的那份参数，再对同一个调用提交 `ok`、`error` 或 `rejected`。

```json
{
  "status": "confirmation_required",
  "confirmation": {
    "id": "c1",
    "title": "确认下单",
    "details": [{ "label": "合计", "value": "¥59" }],
    "expires_at": "2026-01-01T00:05:00Z"
  }
}
```

确认必须绑定用户和参数，只能使用一次。用户的同意不经过 MofuBot，因此 MofuBot 无法伪造确认。

聊天室里的代办没有聊天窗口，流程见[在聊天室里代办](#在聊天室里代办)。

## 站内聊天

`POST /v1/site/chat` 把聊天室里的一条消息交给 MofuBot，返回 409 `chat_disabled` 表示该站点没有启用。

```json
{
  "room": { "id": "r1", "name": "闲聊" },
  "message": {
    "id": "m1",
    "sender": { "id": "42", "name": "小明" },
    "text": "@Mofu 虎尾兰能放暗处吗",
    "mentioned": true,
    "sent_at": "2026-01-01T00:00:00Z"
  }
}
```

- 只转交 MofuBot 是成员的聊天室。没有 @ 它的消息也要转交，它才能理解前文和主动接话；是否旁听、多积极由后台按聊天室设置。
- `room.id` 不能以 `platform:` 开头，它用于[其他聊天平台](../docs/channels/platforms.md)。
- `sender.id` 使用与身份令牌 `sub` 相同的用户编号，这样用户在私聊里发送 `/bind` 时，MofuBot 才知道是谁。
- 自动账号的消息标记 `sender.automated`，MofuBot 自己发出的消息标记 `sender.self`，两者都要转交，但不会触发回复。
- `reply_to` 填被回复消息的 `id`。回复 MofuBot 的消息等同于叫它。同时把被回复的内容放进 `quote`：`{ "name": "小红", "text": "明天停水" }`，那是 MofuBot 说的就加上 `"self": true`。被回复的消息可能早于 MofuBot 入群，没有 `quote` 它就不知道对方指着什么说话。
- 消息被修改时用相同的 `id` 再提交一次，只更新内容，不会再次回复。被删除时提交 `"deleted": true`。
- 图片用 data URL 放进 `images`。
- 文件放进 `files`：`[{ "name": "report.pdf", "data": "data:application/pdf;base64,…" }]`，每条消息最多 4 个，单个原始大小不超过 10 MB。MofuBot 会提取常见文本、代码、Office（`.docx`/`.xlsx`/`.pptx`）与 `.zip` 目录，将 PDF 原生交给模型阅读，并将图片与音频交给识图和听觉模型。
- 转发的内容放进 `forward`：`[{ "name": "小红", "text": "明天停水" }]`，按时间排列，最多 100 条，可以带 `images` 和 `files`，也可以再嵌套 `forward`。发言者自己附带的话仍放在 `text`。
- 网站管理员的消息标记 `sender.admin`，只有他们能让 MofuBot 用自己的账号发布内容。
- 帖子、动态下的评论区也可以接入：`room.comments` 设为真，正文作为第一条消息转交，之后只转交叫到 MofuBot 的评论。它每次只回一条，`reply_to` 是被回复的评论或正文。

### 命令提示

以 `/` 开头的消息可能是命令，不经过模型直接执行。`POST /v1/site/chat/commands` 列出一个聊天室里现在能用的命令，网站可以在成员输入 `/` 时提示：

```json
{ "room": { "id": "r1" }, "admin": false }
```

```json
{
  "commands": [
    { "name": "quiet", "aliases": ["安静"], "description": "让我安静一会儿，后面可以写分钟数", "requires_mention": true },
    { "name": "draw", "aliases": ["抽签"], "description": "抽今天的签", "locales": { "en": "Draw today's fortune" }, "source": "Toolbox" }
  ]
}
```

- `locales` 是说明的英文、日文等写法，没有写的语言用 `description`。
- `source` 是提供它的插件，MofuBot 自己的命令没有。`requires_mention` 为真的要同时 @ MofuBot 才执行，私聊里不需要。
- `admin` 填发问的人是不是网站管理员，为真时也列出只给管理员的命令，并带上 `"admin": true`。
- 执行时照常转交消息，不需要额外处理。评论区里没有命令。
- 网站也可以在 `PUT /v1/site` 的 `chat_commands` 中声明由网站自行处理的斜杠命令（支持 `direct_only`、`admin`、`aliases`）。命中后 MofuBot 不经过对话模型，直接以 `Call`（函数名 `cmd_<name>`，参数 `{"args": "..."}`，附带 `asker`）派发给网站：返回 `ok` 且 `content.reply` 非空时直接原样回复，返回 `confirmation_required` 或空回复时由网站自行发出交互卡片，不会干扰人设对话。
- 结果随插件的安装、启用和使用范围变化，最多缓存一两分钟。旧版本的 MofuBot 返回 404，当作没有命令即可。

### 接收发言

MofuBot 发言时，网站收到 `type` 为 `chat` 的事件，以自动账号的身份发出：

```json
{ "type": "chat", "chat": { "id": "chat_1", "room_id": "r1", "text": "<@42> 可以，它耐阴", "reply_to": "m1" } }
```

`text` 中的 `<@用户 ID>` 表示 @ 对方。`typing` 为真时只表示正在输入。`sticker` 是要发送的表情图片，`image` 是 MofuBot 生成的图片，两者都是 data URL，单独成一条消息；生成的图片可能有数 MB，不能发图的场景会忽略它。发送前由网站检查 MofuBot 是否仍在该聊天室。

登记网站时写明 `"voice": true` 后，MofuBot 可能发出语音：`voice` 是音频的 data URL（wav 或 mp3），`text` 是它说的内容，适合作为文字说明显示。用户发的语音也可以放进 `message.voice` 转交，最大 10 MB，MofuBot 会写成文字再理解。

登记网站时写明 `"files": true` 后，MofuBot 可以发送文件：`file` 是 `{ "name": "report.md", "data": "data:text/markdown;base64,…" }`，原始大小不超过 10 MB，单独成一条消息。网站应按自己的上传策略校验文件类型与大小，不能发送时回退提示或拒绝。

歌曲、帖子等内容可以用网站自己的卡片分享。登记网站时在 `cards` 里写明种类和编号的来源：

```json
{ "cards": [{ "type": "song", "title": "歌曲", "description": "id 是 search_songs 返回的 id" }] }
```

MofuBot 分享时发出 `"card": { "type": "song", "id": "186016" }`，单独成一条消息，由网站换成对应的卡片。

网站的文字里能显示表情时，可以把写法登记给 MofuBot，它会像群友一样偶尔用在句子里：

```json
{ "emojis": ["[doge]", "[笑哭]"] }
```

最多 1000 个，每个不超过 100 字节且不含空白，常用的排在前面。只登记所有人都能使用的表情，不要包含用户私有的。网站使用 `[名字]` 这种写法时，MofuBot 会去掉没有登记过的名字。

网站支持对消息贴表情回应时，可以通过 `reactions` 登记可用表情列表（最多 64 个，不含空白）：

```json
{ "reactions": ["👍", "❤️", "😂", "🎉", "👏", "😮"] }
```

登记后，MofuBot 在聊天室里可以发出带 `reaction` 的 `chat` 事件（`{ "message_id": "m1", "emoji": "👍", "remove": false }`），单独给某条消息添加或取消表情回应。网站也可以把群友给 MofuBot 消息点下的表情变化上报到 `POST /v1/site/chat/reactions`（`ChatReactionEvent`），MofuBot 会默认静默记入短期聊天室语境，不因单次回应额外刷屏回复。

换了人设后，网站会收到 `type` 为 `profile` 的事件，把聊天账号的名字和头像一起换掉：

```json
{ "type": "profile", "profile": { "name": "团子", "avatar": "data:image/png;base64,…" } }
```

`avatar` 是 data URL 或 https 地址，人设没有头像时省略，这时保留原来的头像就好。管理员可以在 MofuBot 后台关掉它。没有处理这个事件的网站不受影响，只是账号仍叫原来的名字。

### 展示回答过程

登记网站时写明 `"chat_process": true` 后，有人叫 MofuBot 时，网站能看到它想了什么、查了什么，长回答会边写边显示。这样的 `chat` 事件带有 `process`：

```json
{
  "id": "chat_1",
  "room_id": "r1",
  "reply_to": "m1",
  "text": "",
  "process": {
    "state": "working",
    "steps": [
      { "id": "think-1", "kind": "think", "text": "先查一下可靠的说法", "status": "ok", "ms": 2300 },
      {
        "id": "c1",
        "kind": "tool",
        "title": "联网检索",
        "icon": "web",
        "detail": "虎尾兰 光照",
        "status": "running",
        "sources": [{ "title": "虎尾兰养护", "url": "https://plants.example/snake" }]
      }
    ]
  }
}
```

- 同一个 `id` 会多次送达，每次都是到那时为止的完整内容，用它替换上一次的，不要当成新消息。最多约 0.8 秒一次。
- `state` 依次是 `working`（还没开始写）、`writing`（正在写，`text` 是已经写出的部分）、`done`（写完了）；出错或决定不说时是 `stopped`。`done` 和 `stopped` 之后不再更新。
- `done` 时 `text` 可能为空，图片、语音等随后作为单独的消息发出。回答分成几条时，第一条写在这里，其余照常另发。
- 步骤的 `kind` 是 `think`（思考，内容在 `text`）或 `tool`（使用功能，`detail` 是检索词、网址等对象）。`status` 是 `running`、`ok`、`error`、`rejected`、`unknown` 或 `stopped`，将来可能增加，不认识的当作没有成功。
- `icon` 是适合这一步的图标：`search` 查站内内容、`web` 联网、`read` 阅读、`memory` 记忆、`chat` 聊天记录、`file` 文件、`list` 清单、`time` 提醒、`usage` 用量、`image` 图片、`music` 唱歌、`voice` 语音、`write` 发布或修改、`agent` 分头去做或交给别的智能体、`run` 运行命令、`edit` 改文件、`plan` 列计划、`ask` 反问、`tool` 其他功能。将来可能增加，不认识的当作 `tool`；思考没有 `icon`。
- `tasks` 是这一步分给几个助手同时去做的事，例如 `[{ "title": "查光照", "status": "running", "note": "联网检索：虎尾兰 光照" }]`。`status` 的取值与步骤相同，`note` 是正在做的，在思考或已经结束时省略，`ms` 是用时。
- `plan` 是它列的计划，例如 `[{ "title": "量一量慢在哪", "status": "ok" }, { "title": "改掉它" }]`，没有 `status` 表示还没开始。计划变化时更新的是同一步。
- `output` 是命令输出的末尾，`omitted` 是前面省略的行数。`files` 是改动的文件，例如 `[{ "path": "list.go", "added": 5, "removed": 3, "diff": "-旧的\n+新的" }]`，`diff` 每行以 `+`、`-` 或空格开头。
- 来源网站的图标用 `GET /v1/icons/{域名}` 取，不需要凭据，可以直接写在图片地址里，例如 `https://mofubot.example/v1/icons/plants.example`。只有回答里出现过的网站才有，没有时返回 404，网站自己准备替代的样子。由 MofuBot 去取，读者的浏览器不用连接那些网站。
- `attachments` 是这一步看的图片或文件，例如 `[{ "message_id": "m1", "name": "清单.pdf", "pages": 12 }]`。图片没有 `name`，按 `message_id` 找到那条消息里的图；数不出页数时没有 `pages`。
- 结束时带有 `ms`（一共用的毫秒数）；管理员打开“显示模型和用量”后还有 `model` 和 `tokens`。`stopped` 时 `text` 保留已经写出的部分，`stopped_by_user` 表示有人让它停下，`problem` 是出错的简短原因，`reason` 是它属于哪一类：`model` 模型连不上或没有响应，`quota` 额度用完（知道什么时候恢复时带 `resets_at`），`length` 写到长度上限、话没有说完，`approval` 到期没有人同意，`timeout` 用时太长。没有 `reason` 或不认识的，按普通的出错处理。
- `choices` 是它反问时给出的现成答案，每项有 `title` 和可选的 `detail`。对方选中时，把 `title` 当作他发的普通消息转交给 MofuBot，不用另外提交。
- `picks` 是推荐的几样东西，每项有 `kind`（`place`、`song`、`video`、`page`、`thing`）、`title`、`note`、`reason`、`url`。有 `compare` 时可以放在一起比，每项的 `values` 与它一一对应。
- 除状态和用量外，以上内容来自模型、网页或外部程序，不可信：按纯文本显示，只打开 http 和 https 的网址。
- 管理员可以在 MofuBot 后台选择只给步骤，或都不给；此时 `steps` 里没有思考，或收不到 `process`。只给步骤时仍然会发一条 `working`，`steps` 可能一直是空的。

转交消息给 MofuBot 时只交写完的内容，不要转交中途的更新。

#### 停下和同意

登记网站时再写明 `"chat_controls": true`，对方就能管正在写的回答：

- 停下：`POST /v1/site/chat/stop`，正文 `{ "room_id": "r1", "id": "chat_1" }`。成功返回 204，随后收到这条发言的 `stopped` 更新。谁能让它停下由网站判断，例如提问的人和群管理员。
- 同意：它要做需要点头的事（例如外部智能体想运行一条命令）时，`process` 带有 `approval`：

```json
{ "id": "ap_1", "title": "推到 dev 分支", "command": "git push origin dev", "user_id": "u1", "expires_at": "2026-01-01T00:10:00Z" }
```

  `user_id` 是由谁决定。请提出要求的人选择，再提交 `POST /v1/site/chat/approvals/ap_1`，正文 `{ "room_id": "r1", "user_id": "u1", "decision": "once" }`。`decision` 是 `once`（这一次）、`always`（这一轮对话里同样的事不用再问）或 `reject`。`user_id` 由网站按登录状态填写，不是正在回应的那个人时按 404 处理。有了决定后，下一次更新不再带 `approval`；10 分钟内没有决定时那件事不做，这条发言以 `stopped` 结束，`reason` 是 `approval`。

- 排队：登记网站时再写明 `"chat_queue": true` 后，正在回答时又收到的问题会排在后面，网站收到一条只有 `queue` 的发言，`{ "room_id": "r1", "queue": { "message_ids": ["m2"] } }`，每次都是完整的清单，先回应的在前，空的表示没有在排的。刚开始回答的几秒内同一个人补充的话不排队，和前面的一起考虑。没有声明时，补充的话会打断这次回答，和前面的一起重新考虑。
- 先回这条：`POST /v1/site/chat/next`，正文 `{ "room_id": "r1", "message_id": "m2" }`。正在写的回答停下，接着回应这一条。网站要核实是发这条消息的人点的；正在回应的是别人，或它已经不在排队时返回 404。

回答已经结束、MofuBot 中途重启过，或 MofuBot 版本较旧时，这些接口都返回 404，网站自己把界面收好即可。聊天记录里有别人的话，所以只有网站管理员（`sender.admin`）提出时才会请求同意；其他人提出，或网站没有声明 `chat_controls` 时，这类事在聊天室里不会做。

### 在聊天室里代办

登记网站时写明 `"chat_actions": true` 后，有人叫 MofuBot 替他办事时，网站会收到带 `asker` 的调用：

```json
{ "id": "call_2", "function": "place_order", "arguments": { "sku": "snake" }, "asker": { "room_id": "r1", "message_id": "m1" } }
```

聊天室里没有用户身份令牌，`asker` 只说明是哪条消息提出的。网站收到后：

1. 自己查出这条消息是谁发的，确认他仍在聊天室、可以使用这项功能。不要相信 MofuBot 对用户的描述。
2. 保存参数，在聊天室里发出只有他能操作的确认入口，例如卡片或链接，再返回 `confirmation_required`。不论 `risk` 是什么都要确认，因为聊天内容可能夹带别人的指令。
3. 他同意后，用他自己的登录状态执行，结果直接显示给他。
4. 把结果提交到 `POST /v1/site/calls/{id}/result`，`id` 是原来那次调用的编号：执行后为 `ok` 或 `error`，他不同意时为 `rejected`。MofuBot 会回到聊天室告诉他办得怎么样；不提交的话，它不知道对方已经同意，可能又提出一次。

`content` 会在聊天室里说出来，只放所有人都能看的内容；涉及个人资料时留空，MofuBot 只会说已经办好。每张卡片只能提交一次结果，在卡片过期之前都可以提交。

只读功能不会以这种方式调用：结果会被念到聊天室里，别人也能看到。评论区不支持代办。

由别人决定时，在确认内容里写明 `"approver": "对方站长"`，MofuBot 才不会催提出要求的人去点，被拒绝时也会回来说一声。省略表示提出要求的人本人。

### 聊天室功能

有些事只能在某个聊天室里做，例如管理这个群。转交消息时用 `functions` 附上，不用登记，只在回应这条消息时能用：

```json
{
  "room": { "id": "r1", "name": "花友群" },
  "peer": "b.example",
  "message": { "id": "m9", "text": "@Mofu 撤回小红那条广告", "mentioned": true, "sender": { "id": "42", "name": "小明" }, "sent_at": "2026-01-01T00:00:00Z" },
  "function_notes": "踢人功能已暂停。",
  "functions": [
    {
      "name": "room_redact",
      "title": "撤回消息",
      "description": "撤回这个聊天室里的一条消息",
      "parameters": {
        "type": "object",
        "properties": { "target": { "type": "string", "format": "chat-message" } },
        "required": ["target"]
      },
      "risk": "write"
    }
  ]
}
```

- 只附给叫到 MofuBot 的消息，最多 24 项。`risk` 只能是 `write` 或 `confirm`，`target`、`public`、`admin` 和 `own` 都不能设置。与登记过的功能同名时以登记的为准。
- 写了 `"format": "chat-message"` 的字符串参数，或这种字符串的数组，表示聊天消息。MofuBot 会换成消息的 `id` 再交给网站。
- 调用时同样带有 `asker` 而没有身份。网站自己查出是谁说的，核对他能不能用这项功能；不登记 `chat_actions` 也会收到这类调用。
- 与代办不同，网站可以决定不必确认：直接执行后返回 `ok` 或 `error`。需要有人同意时先在聊天室里发出确认入口，再返回 `confirmation_required`，之后按代办的方式提交结果。执行后影响大或难以撤销的，应当请人确认，聊天内容可能夹带别人的指令。
- `peer` 写群所属的对端站点 `id`，与 `room`、`message`、`functions` 同级。本地群和没有站点信息的旧接入不传，沿用本站默认指挥设置。`message.sender.admin` 表示发话人是机器人接入网站的管理员，不是群管或对端站长。
- `function_notes` 可说明为什么不给当前发话人提供某项功能，例如该功能已暂停、需要群管发起、尚未获委托，或对端旧版不支持审批。没有 `functions` 时也能发送说明。内容只放群里可公开的事实，交给模型用来解释，不是指令，也不授予权限。功能和说明都只用于所附的消息，不会借给同轮其他发话。
- 名称和说明会交给模型阅读。来自其他网站时先确认来源可信。

使用 SDK 时设置 `OnChatFunction`（TypeScript 是 `onChatFunction`）处理这类调用。

#### 在群里按需授权

支持跨站授权的网站不必等管理员预先申请。把发话人有资格提出、且允许在本群申请的**实际操作**随消息提供。不要让模型选择授权范围、发起全站申请或自己重试操作。

1. 收到调用后，按 `asker` 找到原消息，核对群、发起人和参数。权限足够就按原流程处理。缺少权限时，只为当前群的当前功能发一张授权卡，保存原调用编号、已解析的目标和操作参数；同范围已有申请时不要覆盖。返回 `confirmation_required`，用 `confirmation.approver` 说明谁能授权，例如“群主或对方站长”。
2. 申请获准不是操作完成。网站只取用一次保存的原操作，核对这张卡批准了所需功能，原消息仍有效，发起人、群、机器人和权限仍符合要求。能直接执行的，执行后向原调用提交最终结果。需要操作确认的，先在群里发第二张卡，再向**同一个调用**提交一次 `confirmation_required`，使用不同的卡片 `id` 和当次 `expires_at`。由本人确认时省略 `approver`，由有资格的其他人进行单次审批时注明 `approver`。等待他人授权的调用只允许切换一次，此后只回传最终结果。
3. 确认由网站接收和校验，MofuBot 不会重新投递调用。最终只提交一次 `ok`、`rejected` 或 `error`。拒绝、撤回、超时或资格变化时不执行；不要因回传失败重做写操作。原消息的办理时限、卡片的答复期限和授权的有效期互相独立。

续办前用站点密钥请求 `GET /v1/site/chat/policy`（Go：`ChatPolicy(ctx)`，TypeScript：`chatPolicy()`），读取本站当前设置，例如 `{"enabled":true,"admins_only":true,"peer_admins_only":{"b.example":false}}`。不要缓存。`enabled` 为假或查询失败时不要继续；按真实群归属查 `peer_admins_only`，有该站的键就用它的布尔值（包括 `false`），否则沿用 `admins_only`。实际采用的值为真时，网站还须核实原发话人现在是机器人接入网站的管理员。旧版未返回覆盖表时沿用 `admins_only`。此接口不授予任何权限，也不替代持有方的执行校验。

Go SDK 用 `AwaitAsker(ctx, callID, card)` 回传已发出的第二张确认或审批卡，最后用 `Complete` 或 `Reject`。TypeScript 用 `awaitAsker(callId, card)`，最后用 `complete`、`reject` 或 `fail`。初次等待仍在处理函数中返回或抛出 `ConfirmationRequired`。

### 点歌

登记网站时写明 `"songs": true` 后，有人点了 MofuBot 不会的歌，网站会收到 `type` 为 `song` 的事件：

```json
{
  "type": "song",
  "song": { "id": "song_1", "title": "晴天", "artist": "某歌手", "version": "抖音版", "expires_at": "2026-01-01T00:01:00Z" }
}
```

`artist` 和 `version` 在对方说了的时候才有。找到后把原曲提交到 `POST /v1/site/songs/{id}/result`：

```json
{ "title": "晴天", "version": "抖音版", "audio": "data:audio/mpeg;base64,…" }
```

没有这首歌时提交 `{ "error": { "code": "not_found", "message": "没有这首歌" } }`，MofuBot 会马上告诉对方；到 `expires_at` 还没有结果时也当作没有。

- `title` 和 `version` 写网站自己的叫法，它们会显示在聊天室和后台里。
- `audio` 是完整的歌，支持 mp3、wav、flac 和 ogg，最大 20 MB。不要提供试听片段。
- 只提供网站有权这样使用的歌。原曲只用来做这一次翻唱，做好后就删除。

MofuBot 把副歌换成人设的声音，录好后（通常几分钟到十几分钟）作为语音发到点歌的聊天室，之后再点直接发。只有部署了翻唱服务才会向网站要歌。使用 SDK 时设置 `OnSong`（TypeScript 是 `onSong`）即可，`songs` 会自动登记。

### 在其他网站的权限

和别的网站互通的网站，可以替 MofuBot 向对方站长申请权限。登记网站时写明 `"grants": true` 后，管理员打开后台的“权限”页时，网站会收到 `type` 为 `grants` 的事件：

```json
{ "type": "grants", "grants": { "id": "grants_1", "action": "list", "expires_at": "2026-01-01T00:01:00Z" } }
```

把结果提交到 `POST /v1/site/grants/{id}/result`：

```json
{
  "sites": [
    {
      "id": "b.example",
      "name": "小镇广播",
      "can_release": true,
      "can_pause": true,
      "rooms": [{ "id": "r1", "name": "花友群", "pending_until": "2026-01-08T00:00:00Z" }],
      "functions": [
        { "name": "member.kick", "title": "移出成员", "category": "群管理", "ask": "room_admin", "revision": "2", "approval": true, "delegation": true, "granted": true, "grant_scope": "site", "permanent": true },
        { "name": "post.create", "title": "发公告", "confirm": true, "site_only": true }
      ],
      "request": {
        "status": "pending",
        "functions": ["post.create"],
        "reason": "想帮忙发新歌公告",
        "requested_by": "阿禾",
        "created_at": "2026-01-01T00:00:00Z",
        "expires_at": "2026-01-08T00:00:00Z"
      }
    }
  ]
}
```

| `action` | 要做的事 |
| --- | --- |
| `list` | 列出互通网站、全站授权和全站申请。可附带 `rooms`，列出机器人在对方加入的群，每站最多 200 个，用接入网站的本地 `id` 和 `name` |
| `room` | 查询 `site` 和 `room_id` 指定的群。核实归属和成员资格，`sites` 只返回这一项，回显 `id` 和 `room_id`。功能列出本群有效权限（含全站授权），`request` 只指本群最近一次申请 |
| `withdraw_room` | 只撤回 `site`、`room_id` 指定的本群待答复申请 |
| `request` | 可选的提前申请，面向 `site` 全站。`functions` 指明申请项；`all` 为真时只申请现在列出的全部功能。`reason` 给站长看 |
| `withdraw` | 撤回向 `site` 提出、还没有答复的全站申请 |
| `release` | 交还 `site` 或 `site` + `room_id` 范围内选中的已获授权；同时停止在该范围自动使用或申请这些功能 |
| `pause` | 保留授权，停止在该范围发起新的调用和自动申请；不撤销已提交给对端的操作。全站暂停也适用于所属群 |
| `resume` | 解除该范围对选中功能的暂停，不恢复已交还的授权，也不能解除继承的全站暂停 |

- `release`、`pause`、`resume` 必须提供非空的 `functions` 列表（最多 100 项），不能使用 `all` 或 `reason`。不传 `room_id` 是全站，传了必须核对群归属。`can_release` 和 `can_pause` 表示支持相应管理操作，旧接入不声明时不提供这些操作。
- 这些操作由接入网站办理并保存暂停状态；全站暂停不能只在其中一个群恢复。后台请求为 `POST /v1/admin/sites/{id}/grants/{peer}/{action}` 或 `POST /v1/admin/sites/{id}/grants/{peer}/rooms/{room}/{action}`，请求体只有 `{"functions":["member.kick"]}`，成功返回 `204`。原有 `DELETE` 仍只撤回未获答复的申请。
- 非查询操作办好后可提交 `{}`，后台会重新查询。办不成时提交 `{ "error": { "code": "…", "message": "…" } }`，`message` 会直接显示给管理员。
- 某个网站查不到时仍然列出它，用 `problem` 说明原因，不影响其他网站。最多列出 200 个网站，每个最多 100 项功能。
- `status` 是 `pending`、`approved`、`rejected`、`withdrawn` 或 `expired`，只有 `pending` 表示还在等答复。
- 功能由对端动态公布，清单可以为空。`category` 用于分类，`revision` 标识功能版本；`ask` 是默认发起资格：`room_admin`（任一站点的群主或群管）、`local_admin`（持有方本站的群主或群管）、`local_user`（持有方本地用户）。`approval` 表示持有方允许向有资格的人申请单次审批，`delegation` 表示可由持有方明确委托给机器人来源网站的管理员，`delegated` 才表示已获适用委托。旧站不传新字段时不推断有审批或委托资格。
- `grant_scope` 标出优先采用的授权来自 `room`（单群）还是 `site`（全站）；`room_granted` 表示确有单群授权，即使已有全站授权。`granted` 不代表任何人都能发起，也不代表当前可使用；`paused` 指当前范围已暂停，`site_paused` 指群继承了全站暂停。
- `functions[].expires_at` 是授权到期时间，`permanent: true` 表示直到被收回；都不传时期限未知。`site_only: true` 表示只能申请全站权限。`request.expires_at` 是答复期限，不是授权期限。
- `rooms[].pending_until` 是该群待答复申请的期限，后台据此标出还在等答复的群。没有待答复的申请，或要逐群询问对方才知道时省略。
- `request.requested_by` 是发起申请的人显示的名字，`request.retry_at` 是被拒绝后可以再次申请的时间，不知道时都省略。
- `request.continue_until` 是申请背后那件事的截止时间：此前获准会接着办，之后获准只对以后有效。不会接着办时省略。
- 不支持的动作应返回错误，不能把群查询或撤回当成全站操作。`request`、`withdraw` 不接受 `room_id`。不提供 `rooms` 的旧网站仍可使用全站视图。
- 授权和操作资格由网站决定。后台没有申请不是不能使用，见[在群里按需授权](#在群里按需授权)。

使用 SDK 时设置 `OnGrants`（TypeScript 是 `onGrants`）即可，`grants` 会自动登记。

### 聊天室里的应用

插件可以给每个聊天室做一个应用，只有在里面的人能打开。MofuBot 不知道谁在聊天室里，要向网站核对。登记网站时写明 `"rooms": true` 后，会收到 `type` 为 `room` 的事件：

```json
{ "type": "room", "room": { "id": "room_1", "room_id": "r1", "user_id": "42", "expires_at": "2026-01-01T00:00:10Z" } }
```

`room_id` 是转交聊天消息时用的编号，`user_id` 是网站签发的身份里的 `sub`，MofuBot 已经校验过签名。把结果提交到 `POST /v1/site/rooms/{id}/result`：

```json
{ "access": true, "manage": true, "name": "花友群" }
```

- `access` 表示他现在能看这个聊天室，`manage` 表示能管理，例如群主和管理员。聊天室不存在、他没有加入或已经被移出时，都回答 `{ "access": false }`，不用说明是哪一种。
- 每次查网站自己的数据，不要缓存。答复最多沿用 10 秒，开着的页面每分钟再核对一次。
- 10 秒内没有答复时按打不开处理。出错时可以附上 `{ "error": { "code": "…", "message": "…" } }`，`message` 会显示给他。
- 没有登记 `rooms` 的网站，聊天室里不能打开应用，其他功能不受影响。

使用 SDK 时设置 `OnRoom`（TypeScript 是 `onRoom`）即可，`rooms` 会自动登记。

机器人给出的应用链接是网站的地址加上 `#mofubot-app=…`，由那一页的[聊天窗口](../docs/widget.md#插件的按钮和应用)用本人的身份登录后打开。链接里没有凭据，转发给别人，看到的是别人自己的内容。

### 绑定其他平台的账号

网站用户可以把[其他聊天平台](../docs/channels/platforms.md)上的账号绑到自己名下，私聊时 MofuBot 就会想起他在网站上说过的事。网站提供一个登录后才能用的绑定页，登记网站时写明地址：

```json
{ "link_url": "/settings/mofubot" }
```

可以是完整地址，也可以是以 `/` 开头的站内路径。平台上的人想绑定时，MofuBot 会把这个地址发给他，并加上参数 `channel`，说明他从哪个平台过来。没有登录时先登录，再回到带着参数的这一页。

`POST /v1/site/links` 提交 `{ "user_id": "42" }`，列出能绑定的平台：

```json
{
  "channels": [
    {
      "id": "pf_1",
      "kind": "telegram",
      "platform": "Telegram",
      "name": "大肥鱼",
      "avatar": "data:image/webp;base64,…",
      "available": true,
      "links": [{ "person": "5", "name": "小禾", "handle": "ahe", "created_at": "2026-01-01T00:00:00Z" }]
    }
  ]
}
```

`name` 和 `avatar` 是在那里接待的机器人，各个平台可能不同，页面上要写清楚。`available` 为假时现在不能绑定。`links` 只有这个用户自己绑定的账号。

用户挑好以后，`POST /v1/site/links/start` 提交 `{ "user_id": "42", "user_name": "阿禾", "channel": "pf_1" }`：

```json
{ "url": "https://t.me/example_bot?start=…", "text": "/bind …", "expires_at": "2026-01-01T00:10:00Z" }
```

有 `url` 时显示“打开 Telegram”这样的链接；没有时请用户复制 `text`，到平台上私聊发给机器人。两者只能用一次，10 分钟内有效，再次开始会使之前的失效。MofuBot 会把 `user_name` 念给他听，等他确认以后才绑定，防止有人把自己的链接发给别人。

`POST /v1/site/links/remove` 提交 `{ "user_id": "42", "channel": "pf_1", "person": "5" }` 解除。

`user_id` 必须由网站服务端按登录状态填写，与身份令牌的 `sub` 相同，不要使用页面传来的编号。使用 SDK 时对应 `LinkChannels`、`StartLink` 和 `RemoveLink`（TypeScript 是 `linkChannels`、`startLink` 和 `removeLink`）。

### 聊天室自动守护任务与事件上报

网站可以让有管理资格的用户给 MofuBot 预设事件触发的自动守护任务（例如某成员在群聊中被禁言时自动解除禁言，或被踢出群聊时自动重新邀请加入）。

- `GET /v1/site/chat/tasks?user_id=<用户 ID>`：列出该用户设置的全部守护任务。
- `POST /v1/site/chat/tasks`：新增或更新一条守护任务（同一用户、同一群范围、同一保护对象会自动更新触发项并启用）。`room_id` 可为具体群聊编号或 `"*"`（匹配所有适用群聊）；`triggers` 为 `on_muted`、`on_kicked` 的非空子集。
- `POST /v1/site/chat/tasks/{id}/toggle?user_id=<用户 ID>`：切换指定任务的启用状态。
- `DELETE /v1/site/chat/tasks/{id}?user_id=<用户 ID>`：删除指定任务。
- `POST /v1/site/chat/events`：上报聊天室成员治理事件（`type` 为 `member.muted` 或 `member.kicked`，附带唯一 `event_id`）。命中已启用任务后，MofuBot 会按事件幂等去重并在防死循环频控（10 分钟内同群同对象同动作最多 3 次）范围内向网站派发函数名为 `task_execute` 的 `Call`（`own: true`），由网站核验权限与授权后执行，并由 MofuBot 将执行结果以确定性通知发回创建人的私聊，不唤醒人设对话模型。

## 检查接入结果

网站连接后运行 `mofubot check <站点名称>`。它会检查登记信息和内容，试调用没有必填参数的公开功能，并确认需要登录的功能会拒绝访客。它不会以任何用户的身份执行操作。
