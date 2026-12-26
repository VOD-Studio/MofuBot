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

其他语言直接按[接入协议](../protocol/README.md)发 HTTP 请求即可。接好后运行 `./bin/mofubot check <名称>` 检查是否符合协议。

- **内容**：推送的内容视为对所有人公开。只有部分人能看的数据不要推送，登记成功能，由网站按当前用户的权限返回。
- **功能**：网站在执行时校验权限。会修改数据的功能先请本人确认，确认结果由页面直接交给网站，MofuBot 不能代替用户同意。
- **身份**：网站用自己的私钥签发身份令牌，MofuBot 只持有公钥，不能伪造用户。

## 嵌入聊天窗口

窗口默认关闭，在后台“渠道”里网站的“设置”里打开“在网站上显示”后出现。同一页可以复制带有站点 ID 的嵌入代码，放在页面末尾：

```html
<script src="https://bot.example.com/widget.js" data-site="<站点 ID>" defer></script>
<script>
  addEventListener("mofubot:ready", ({ detail: bot }) => {
    // 返回网站签发的身份令牌，访客返回空值
    bot.identity(async () => (await fetch("/mofubot/identity")).text());
    // 用户点下确认后，直接请求网站自己的接口
    bot.confirm((id, approve) => submitDecision(id, approve));
    // 实现登记为 page 的功能
    bot.on("open_page", ({ path }) => location.assign(path));
  });
</script>
```

脚本会自动在页面角落放一个悬浮窗口。用户登录或退出后调用 `bot.refresh()`。单页应用可以用 `bot.navigate((url) => …)` 接管站内链接。加上 `data-launcher="none"` 可以隐藏按钮，改用 `bot.open()` 打开。

### 用标签控制位置

聊天窗口是标准的 Web Component，不依赖框架。想自己决定放在哪里，或在[框架里使用](#在框架里使用)时，去掉脚本上的 `data-site`，直接写标签：

```html
<mofubot-widget id="bot" site="<站点 ID>" mode="inline"></mofubot-widget>
<script>
  bot.identity = async () => (await fetch("/mofubot/identity")).text();
  bot.confirm = (id, approve) => submitDecision(id, approve);
  customElements.whenDefined("mofubot-widget").then(() => {
    bot.on("open_page", ({ path }) => location.assign(path));
  });
</script>
<script src="https://bot.example.com/widget.js" defer></script>
```

| 属性 | 作用 |
| --- | --- |
| `site` | 站点 ID，必填 |
| `mode` | `floating` 悬浮在页面角落（默认）；`inline` 占据标签所在的位置并一直展开，高度默认 640px，用 CSS 设置标签的宽高 |
| `theme` | `light`、`dark` 或 `auto`（默认） |
| `launcher` | 设为 `none` 隐藏悬浮时的按钮 |
| `endpoint` | MofuBot 的地址，默认与脚本相同；用 `import` 加载脚本时必须填写 |

- `identity`、`confirm`、`navigate` 是函数，只能用 JavaScript 赋值。
- 方法有 `on()`、`refresh()`、`open()`、`close()` 和 `send()`，脚本加载完才能调用；`ready` 表示是否可用。
- 可用后标签触发 `mofubot:available` 事件，打开和关闭时触发 `mofubot:toggle`。
- 标签从页面移除后停止接收并清理，正在说的话会由服务端说完，再放回来时能接着看。同一个网站在一个页面里只放一个，否则两边会显示同一段对话。

### 在框架里使用

**先加载脚本，再启动应用**：把 `<script src="…/widget.js" defer></script>` 放在 `<head>` 里、应用的脚本之前。脚本来得晚时标签照样显示，但有些框架会丢掉 `identity`、`confirm`、`navigate` 这几个函数，用户会被当成访客。

| 框架 | 写法 |
| --- | --- |
| React 19、Preact | `<mofubot-widget site="…" identity={identity} confirm={confirm} />` |
| React 18 及更早 | 用 `ref` 拿到标签，在 `useLayoutEffect` 里给 `identity`、`confirm` 赋值 |
| Vue 3 | `<mofubot-widget site="…" :identity.prop="identity" :confirm.prop="confirm" />`，并在编译选项里设置 `isCustomElement: (tag) => tag === "mofubot-widget"` |
| Svelte 5 | `<mofubot-widget site="…" {identity} {confirm}></mofubot-widget>` |
| Angular | `<mofubot-widget site="…" [identity]="identity" [confirm]="confirm"></mofubot-widget>`，并在组件里加上 `schemas: [CUSTOM_ELEMENTS_SCHEMA]` |
| Solid | `<mofubot-widget site="…" prop:identity={identity} prop:confirm={confirm} />` |

无法保证加载顺序时，用框架的 `ref` 取得标签再赋值，任何时候都有效。服务端渲染的页面也用这种写法，并放在只在浏览器里运行的代码中。

### 外观

窗口的颜色和位置在后台设置，浅色和深色的底色都由这一个颜色推算。默认跟随系统的深色模式，也可以用 `bot.theme("light" | "dark" | "auto")` 或标签的 `theme` 属性指定。样式隔离在 Shadow DOM 里，需要细调时在页面上给 `mofubot-widget` 设置这些变量：

| 变量 | 作用 |
| --- | --- |
| `--mofubot-accent` | 主题色，优先于后台里选的颜色 |
| `--mofubot-bg`、`--mofubot-surface` | 窗口底色；气泡和卡片的底色 |
| `--mofubot-text`、`--mofubot-muted` | 文字与次要文字的颜色 |
| `--mofubot-font`、`--mofubot-radius` | 字体；窗口圆角 |
| `--mofubot-side`、`--mofubot-bottom`、`--mofubot-z` | 离侧边和底部的距离；层级 |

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

决定之后触发 `mofubot:decided` 事件。两个标签都可以用 `theme` 指定 `light` 或 `dark`，默认跟随系统；框架里的写法与[聊天窗口](#在框架里使用)相同，Vue 的 `isCustomElement` 改成 `(tag) => tag.startsWith("mofubot-")`。

## 补充资料

网站上没有、但希望它知道的内容，例如常见问题和活动说明，可以在后台“渠道”里那个网站的“内容检索”里添加，或导入 UTF-8 的文本与 Markdown 文件。它们和网站推送的内容一起检索，对所有访客公开，网站推送和核对清单时不会改动它们。填写出处后，回答会附上链接。
