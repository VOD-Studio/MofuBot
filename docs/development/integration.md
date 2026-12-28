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

接好后的窗口怎么放到页面上，见[放上聊天窗口](../widget.md)。其他语言直接按[接入协议](../../protocol/README.md)发 HTTP 请求即可。接好后运行 `./bin/mofubot check <名称>` 检查是否符合协议。

- **内容**：推送的内容视为对所有人公开。只有部分人能看的数据不要推送，登记成功能，由网站按当前用户的权限返回。
- **功能**：网站在执行时校验权限。会修改数据的功能先请本人确认，确认结果由页面直接交给网站，MofuBot 不能代替用户同意。
- **身份**：网站用自己的私钥签发身份令牌，MofuBot 只持有公钥，不能伪造用户。
- **聊天室里的应用**：插件可以给每个聊天室做一个应用。网站设置 `OnRoom`（Node.js 是 `onRoom`），说明一个用户现在能不能看某个聊天室、能不能管理；不设置时，聊天室里打不开应用，别的都照常。

## 补充资料

网站上没有、但希望它知道的内容，例如常见问题和活动说明，可以在后台“渠道”里那个网站的“内容检索”里添加，或导入 UTF-8 的文本与 Markdown 文件。它们和网站推送的内容一起检索，对所有访客公开，网站推送和核对清单时不会改动它们。填写出处后，回答会附上链接。
