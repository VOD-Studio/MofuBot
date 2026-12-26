# 接入网站

网站主动连接 MofuBot，全部请求都由网站发起，因此网站不用对外开放新的接口。没有推送的内容它不知道，没有登记的功能它用不了。

先在后台“渠道 → 加一个地方”里选“网站”，填写名称，生成密钥，再把密钥放进网站服务端的配置；命令行 `mofubot site add <名称>` 效果相同。密钥只显示一次。

## 用 SDK 接入

Node.js：

```ts
const bot = new MofuBot({ endpoint, siteKey, identityKey, site, source });
bot.handle(
  { name: "my_orders", title: "我的订单", description: "列出当前用户的订单", risk: "read" },
  (_args, { user }) => orders.listFor(user!.sub),
);
await bot.run(signal);
```

Go：

```go
bot, err := mofubot.New(mofubot.Options{
	Endpoint: "http://mofubot:8787", SiteKey: os.Getenv("MOFUBOT_SITE_KEY"),
	Site:        protocol.Hello{Name: "我的网站", URL: "https://example.com", Origins: []string{"https://example.com"}},
	IdentityKey: privateKey, // Ed25519 私钥，留在网站
	Source:      articles,   // 提供公开内容的清单与正文
})
err = bot.Handle(protocol.Function{
	Name: "my_orders", Title: "我的订单", Description: "列出当前用户的订单", Risk: protocol.RiskRead,
}, func(ctx context.Context, caller mofubot.Caller, args json.RawMessage) (any, error) {
	return orders.ListFor(ctx, caller.User.Subject)
})
go bot.Run(ctx)
```

接好后的窗口怎么放到页面上，见[放上聊天窗口](widget.md)。其他语言直接按[接入协议](../protocol/README.md)发 HTTP 请求即可。接好后运行 `./bin/mofubot check <名称>` 检查是否符合协议。

- **内容**：推送的内容视为对所有人公开。只有部分人能看的数据不要推送，登记成功能，由网站按当前用户的权限返回。
- **功能**：网站在执行时校验权限。会修改数据的功能先请本人确认，确认结果由页面直接交给网站，MofuBot 不能代替用户同意。
- **身份**：网站用自己的私钥签发身份令牌，MofuBot 只持有公钥，不能伪造用户。

## 让机器人帮忙管理网站

踢人、发公告、开游戏这类功能，可以交给机器人去做，但要站长先在网站上同意。登记时加上 `grant` 和 `own`，再告诉 SDK 授权存在哪里、谁是站长：

```ts
const bot = new MofuBot({
  // …
  permissions: {
    load: () => settings.get("mofubot-grants"), // 从未保存过时返回 null
    save: (state) => settings.set("mofubot-grants", state),
    owner: (request) => isOwner(request), // 只有站长能打开授权页面
    // 叫它做事的人自己也要有这项权限；在聊天室里由 asker 指向的消息查出是谁
    allow: async ({ user, asker }, spec) => {
      const id = user?.sub ?? (await messages.senderOf(asker!));
      if (!(await can(id, spec.name))) throw new SiteError("forbidden", "你没有这项权限");
    },
  },
});
bot.handle(
  { name: "kick_member", title: "踢人", description: "把一个人移出聊天室", risk: "confirm", own: true, grant: true },
  // 在聊天窗口里要先保存参数、抛出 ConfirmationRequired，他同意后再执行
  ({ member }: { member: string }, caller) => askBeforeKick(member, caller),
);
// 挂在网站自己的地址下，例如 /mofubot/permissions，GET 和 PUT 都交给它
app.all("/mofubot/permissions", (request) => bot.permissionsHandler(request));
```

Go 的写法相同，填写 `Options.Permissions`，再挂上 `bot.PermissionsHandler()`。

- 后台“渠道”里那个网站的“权限”可以申请几项或全部，也能看到站长同意了哪些。网站管理员也可以在对话里让它去申请。
- 同意和收回只能由站长在网站上操作。网站每次执行都按自己保存的授权核对，收回后马上失效，MofuBot 没有连着也一样。
- 只有本来就有相应权限的人能叫它做，没有人叫它时它不会自己动手。在后台打开“只听管理员的”后，只有网站管理员能叫它。
- 踢人、删除这类难以挽回的操作把 `risk` 设为 `confirm`，每次执行前都要叫它的人再确认。聊天室里的确认需要网站支持[代办](../protocol/README.md#在聊天室里代办)。

### 现成的界面

授权页面和确认卡片都包含在 `widget.js` 里，是标准的 Web Component，各种框架都能用，样式不会和网站互相影响。它们只请求网站自己的接口，不显示聊天窗口也能用。

```html
<script src="https://bot.example.com/widget.js" defer></script>
<mofubot-permissions src="/mofubot/permissions"></mofubot-permissions>
```

`<mofubot-permissions>` 放在只有站长看得到的页面里。授权改变后触发 `mofubot:granted` 事件。

`<mofubot-confirm>` 是请本人确认的卡片，放在聊天室或通知里：

| 属性 | 作用 |
| --- | --- |
| `confirmation` | 网站返回给 MofuBot 的那份 `confirmation`，也可以写成 JSON |
| `decide` | 函数 `(approve, id) => Promise`，直接请求网站自己的接口。失败时抛出错误，内容会显示在卡片上；只能用 JavaScript 赋值 |
| `state` | 已有的结果：`approved`、`rejected` 或 `expired` |
| `note` | 代替按钮的话，例如给旁观的人看的“等小明确认” |

决定之后触发 `mofubot:decided` 事件。两个标签都可以用 `theme` 指定 `light` 或 `dark`，默认跟随系统；框架里的写法与[聊天窗口](widget.md#在框架里使用)相同，Vue 的 `isCustomElement` 改成 `(tag) => tag.startsWith("mofubot-")`。

## 补充资料

网站上没有、但希望它知道的内容，例如常见问题和活动说明，可以在后台“渠道”里那个网站的“内容检索”里添加，或导入 UTF-8 的文本与 Markdown 文件。它们和网站推送的内容一起检索，对所有访客公开，网站推送和核对清单时不会改动它们。填写出处后，回答会附上链接。
