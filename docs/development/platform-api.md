# 对外接口

自己写的程序，或者其他聊天软件的机器人，都可以用密钥收发消息。新增账号时得到密钥，它只显示一次，之后只能更换。

## 转交消息

格式与[接入协议的站内聊天](../../protocol/README.md#站内聊天)相同：

```http
POST /v1/platform/chat
Authorization: Bearer mfp_…
Content-Type: application/json

{
  "room": { "id": "g1", "name": "闲聊" },
  "message": { "id": "1", "sender": { "id": "u1", "name": "小明" }, "text": "在吗", "mentioned": true }
}
```

## 领取要说的话

没有要说的时最多等待 `wait_seconds` 秒。要一直保持领取，45 秒没有领取就视为离线，离线时 MofuBot 不会说话：

```http
POST /v1/platform/events
Authorization: Bearer mfp_…
Content-Type: application/json

{ "wait_seconds": 25, "max": 10 }
```

```json
{ "events": [{ "type": "chat", "chat": { "id": "chat_1", "room_id": "g1", "text": "<@u1> 在的" } }] }
```

- 领取之后不会再次给出，程序要自己保证送达。
- 不需要把 MofuBot 自己的发言再转交回来。对方引用它的话时，`reply_to` 填事件里 `chat` 的 `id`。
- `sender.admin` 不起作用，也没有 `card`。

## 新增一个平台

在 `internal/platform` 里实现 `adapter`，再登记到 `kinds`：

- `run` 连接平台并转交消息，断开时返回错误，重连由外层负责。
- `send` 发出一条消息，把平台不支持的内容换成文字。
- `reachable` 说明现在能不能向某个聊天室发言。
- `abilities` 说明支持图片、语音和群聊中的哪些。

账号管理、权限、绑定、记忆、去重和后台页面都不需要改动。
