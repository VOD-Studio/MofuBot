# 放上聊天窗口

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

脚本会自动在页面角落放一个悬浮窗口。用户登录或退出后调用 `bot.refresh()`。单页应用可以用 `bot.navigate((url) => …)` 接管站内链接。加上 `data-launcher="none"` 可以隐藏按钮，改用 `bot.open()` 打开。登录用户可以在窗口中上传文件（最多 4 个，单个不超过 10 MB），也可以直接下载 MofuBot 生成或附带的文件。

## 用标签控制位置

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

## 插件的按钮和应用

装了[带界面的插件](plugins.md#插件带来的界面)以后，登录的用户能在窗口和站内页面里用到它们：

- 聊天窗口输入框旁有一个拼图按钮，点开是能用的应用和小工具，点击会在页面顶层的统一弹出层里打开，也可以一键在新标签页展开。
- 点一下机器人说的话，能复制它，或交给插件处理，例如记下来。插件只拿到本人点的那一条。
- 机器人在站内聊天室里给出的 `#mofubot-app=…` 链接会被脚本全局自动接管：即使当前页面隐藏了聊天窗口，点链接也会在顶层弹出应用，无需刷新离开当前页面。

站点也可以按需要选择两种进阶接入方式：

1. **使用官方内置标签 `<mofubot-app>`**（自动拉取应用名称、说明与图标，随页面主题切换）：

```html
<!-- 默认入口态：点击在顶层统一弹出层打开 -->
<mofubot-app path="/pad/board~room-1"></mofubot-app>

<!-- 内嵌态：直接在标签位置展开运行（通过 --mofubot-app-height 控制高度） -->
<mofubot-app path="/pad/board~room-1" mode="inline"></mofubot-app>
```

2. **使用站点自己的界面 + SDK 接口**（保留站点原生设计风格，复用 MofuBot 统一运行层）：

```js
const info = await window.MofuBot.appInfo("/pad/board~room-1");
// 用站点自己的卡片展示 info.title / info.description / info.iconUrl，点击后呼出运行层：
await window.MofuBot.openApp("/pad/board~room-1", { title: info?.title });
```

没有登录的人打开应用时会看到登录提示，十分钟内登录并调用 `bot.refresh()` 后会自动接着打开。

## 在框架里使用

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

## 外观

不写代码时，在后台“渠道”里网站的“外观”里调：选一套风格，再改颜色、圆角、字体、背景、气泡、图标和动画，旁边的预览就是真正的窗口，可以换成深色和手机的大小。调好的主题能导出成文件，拿到别的网站导入。左右位置在“设置”里。

默认跟随系统的深色模式，也可以用 `bot.theme("light" | "dark" | "auto")` 或标签的 `theme` 属性指定。

几处都改了同一样东西时，从上到下，前面的说了算：

1. 网页上给 `mofubot-widget` 写的变量和 `::part()`
2. 后台“外观”里自己写的样式
3. 后台“外观”里的其他设置
4. 默认的样子

### 在网页上改

样式隔离在 Shadow DOM 里，网页的 CSS 不会影响窗口。需要细调时给 `mofubot-widget` 设置这些变量：

| 变量 | 作用 |
| --- | --- |
| `--mofubot-accent`、`--mofubot-on-accent` | 主题色；按钮上文字的颜色 |
| `--mofubot-bg`、`--mofubot-surface`、`--mofubot-mine` | 窗口底色；气泡和卡片的底色；访客气泡的底色 |
| `--mofubot-text`、`--mofubot-muted` | 文字与次要文字的颜色 |
| `--mofubot-font`、`--mofubot-radius`、`--mofubot-round` | 字体；窗口圆角；其他圆角的倍数，`1` 是默认，`0` 是直角 |
| `--mofubot-side`、`--mofubot-bottom`、`--mofubot-z` | 离侧边和底部的距离；层级 |

变量不够用时，用 `::part(名称)` 选中一个部位，写任何 CSS：

```css
mofubot-widget {
  --mofubot-surface: #fffdf7;
}
mofubot-widget::part(bubble) {
  border-radius: 4px;
}
mofubot-widget::part(send):hover {
  filter: brightness(1.1);
}
```

| 名称 | 部位 |
| --- | --- |
| `launcher` | 角落的按钮 |
| `window`、`header`、`messages` | 整个窗口；标题栏；对话区 |
| `avatar`、`name`、`status` | 头像；名字；名字下面的状态 |
| `bubble`、`bubble-bot`、`bubble-user` | 所有气泡；机器人的；访客的 |
| `suggestion` | 开场的建议 |
| `process`、`source` | 思考和查找的过程；引用的内容 |
| `picture`、`sticker`、`file` | 图片；表情；文件 |
| `composer`、`input`、`send` | 底部的输入栏；输入的文字；发送按钮 |
| `icon-button`、`menu`、`notice` | 图标按钮；弹出的菜单；提示 |
| `list-item` | 历史和记忆里的一行 |

这些名称以后只加不改。窗口里的类名和 `--mb-` 开头的变量随时会变，不要引用。

确认操作的卡片没有名称，只跟随颜色、圆角和字体。有操作等着用户确认时，后台里写的 CSS 会先停用，确认或取消之后恢复，免得导入的样式藏起或盖住要确认的内容。网页自己的样式不受影响。

### 在后台自己写样式

同一页的“自己写样式”里写 `::part(名称)`，从网页上搬来的 `mofubot-widget::part(名称)` 也能直接用。点部位的名称会加好空的一条。`:host` 指整个标签，可以在里面设置上面的变量。

保存时会检查：图片只能用网站自己的相对地址或 `data:` 图片，不能用 `@import`，免得访客的浏览器去连别的网站。导入别人的主题时，先看一遍里面的样式再保存。

### 用 Tailwind CSS

网页用了 Tailwind 4 时，直接在标签上写类：

```html
<mofubot-widget
  site="<站点 ID>"
  class="[--mofubot-accent:var(--color-pink-400)] [&::part(bubble)]:rounded-lg [&::part(bubble)]:shadow-md"
></mofubot-widget>
```

同一个部位要写很多时，在 CSS 里给它起个变体，之后写 `bubble:rounded-lg`：

```css
@custom-variant bubble (&::part(bubble));
```

用 `data-site` 自动放的窗口没有标签可以写类，改成在 CSS 里 `@apply`：

```css
mofubot-widget::part(bubble) {
  @apply rounded-lg shadow-md;
}
```

后台的“自己写样式”里也能用 `@apply`，网页本身不用装 Tailwind。保存时会展开成普通的 CSS，窗口不会因此变大。除了 Tailwind 自带的颜色，还能用跟随主题的 `accent`、`window`、`surface`、`ink`、`muted`、`mine`，例如 `bg-surface`、`text-ink`；`dark:` 跟随窗口的深色模式，不是系统的。
