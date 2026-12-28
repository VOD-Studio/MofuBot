/** 插件界面的类型，用法见 `sdk/plugin/README.md`。 */

// 由 sdk/plugin/ui 的 `go test ./sdk/plugin/ui -update` 生成，不要手改。

/** Stack 从上到下排列。 */
export interface Stack {
	type: "stack";
	id?: string;
	gap?: "none" | "xs" | "s" | "m" | "l" | "xl";
	align?: "start" | "center" | "end" | "stretch";
	children: Node[];
}

/** Row 从左到右排列，Wrap 让放不下的换行。 */
export interface Row {
	type: "row";
	id?: string;
	gap?: "none" | "xs" | "s" | "m" | "l" | "xl";
	align?: "start" | "center" | "end" | "stretch";
	justify?: "start" | "center" | "end" | "between";
	wrap?: boolean;
	children: Node[];
}

/** Grid 是等宽的格子，列数随宽度变化。 */
export interface Grid {
	type: "grid";
	id?: string;
	/** Min 是一格最窄多宽，poster 适合 2:3 的海报，手机上排两列。 */
	min?: "xs" | "s" | "m" | "l" | "poster";
	/** Columns 是最多几列，0 表示能排几列就几列。 */
	columns?: number;
	gap?: "none" | "xs" | "s" | "m" | "l" | "xl";
	children: Node[];
}

/** Split 把界面分成并排的几栏，每栏各自滚动。 */
export interface Split {
	type: "split";
	id: string;
	panes: Pane[];
	/** Narrow 是窄屏时怎么办：drill 一次只看一栏，逐级进入和返回；tabs 换成标签；stack 上下排。 */
	narrow?: "drill" | "tabs" | "stack";
	/** Active 是窄屏时先看哪一栏，从 0 开始。 */
	active?: number;
}

/** Pane 是 Split 的一栏。 */
export interface Pane {
	title?: string;
	width?: "s" | "m" | "l" | "fill";
	/** Back 是 drill 时返回上一栏所做的事，不写时只在浏览器里返回。 */
	back?: Action;
	/** Head 和 Foot 固定在这一栏的上面和下面，不跟着滚动。放标题、筛选和要一直能点的按钮，不要太高。 */
	head?: Node[];
	children: Node[];
	foot?: Node[];
}

/** Sidebar 是一条固定的边栏和旁边的内容。 */
export interface Sidebar {
	type: "sidebar";
	id: string;
	/** End 放在右边。 */
	end?: boolean;
	side: Node[];
	/** Foot 固定在边栏的下面，不跟着滚动。 */
	foot?: Node[];
	/** Narrow 是窄屏时边栏怎么办：drawer 收进抽屉，top 放到内容上面。 */
	narrow?: "drawer" | "top";
	/** Label 是打开抽屉的按钮的文字。 */
	label?: string;
	children: Node[];
}

/** Container 限制内容的宽度，或垫上底色。Surface 写 dots 是带圆点和胶带的操作区，一屏最多放一个。 */
export interface Container {
	type: "container";
	id?: string;
	width?: "s" | "m" | "l" | "fill";
	surface?: "plain" | "card" | "sunken" | "dots";
	tone?: "mint" | "lemon" | "lilac" | "pink" | "sky" | "muted" | "danger";
	children: Node[];
}

/** Press 让里面的内容整块可以点，适合海报和卡片。Label 给读屏用。 */
export interface Press {
	type: "press";
	id: string;
	label: string;
	action: Action;
	children: Node[];
}

/** Tabs 是一排互斥的选项，选中后改动地址里的 Param。 */
export interface Tabs {
	type: "tabs";
	id: string;
	param: string;
	value: string;
	items: Option[];
	/** Look 默认是 pill；days 排成一整行，适合星期和日期；line 更轻，放在内容中间。 */
	look?: "pill" | "days" | "line";
}

/** Breadcrumbs 是走到这里的路径。 */
export interface Breadcrumbs {
	type: "breadcrumbs";
	items: Crumb[];
}

/** Crumb 是路径里的一级，最后一级不写 To。 */
export interface Crumb {
	text: string;
	to?: string;
}

/** Link 是一段可以点的文字。 */
export interface Link {
	type: "link";
	text: string;
	action: Action;
}

/** Text 是一段文字，不解释任何标记。 */
export interface Text {
	type: "text";
	id?: string;
	text: string;
	style?: "body" | "title" | "note" | "mono";
	tone?: "mint" | "lemon" | "lilac" | "pink" | "sky" | "muted" | "danger";
	/** Lines 是最多几行，多的省略。 */
	lines?: number;
}

/** Heading 是标题，Level 从 1 到 3。 */
export interface Heading {
	type: "heading";
	id?: string;
	text: string;
	level?: number;
}

/** Markdown 是带格式的长文，里面的 HTML 当作普通文字，图片只认 Source 的写法。 */
export interface Markdown {
	type: "markdown";
	id?: string;
	text: string;
	/** Reading 用适合长时间阅读的字号和行距。 */
	reading?: boolean;
}

/** Image 是一张图片。Alt 给读屏用，纯装饰的写空字符串。 */
export interface Image {
	type: "image";
	id?: string;
	src: string;
	alt: string;
	ratio?: "1:1" | "2:3" | "3:4" | "4:3" | "16:9" | "21:9";
	/** Contain 显示完整的图片，不裁剪。 */
	contain?: boolean;
	/** Preview 点一下看大图。 */
	preview?: boolean;
	/** Top 贴在图片上沿，第一项靠左，其余靠右，适合时间和“有新的”这样的标签。 */
	top?: Node[];
	/** Corner 放在图片右下角，适合一个只有图标的按钮。 */
	corner?: Node[];
}

/** Gallery 是一组图片，点开可以逐张看。 */
export interface Gallery {
	type: "gallery";
	id: string;
	images: Image[];
}

/** Banner 是横幅，图片铺满，内容放在上面。 */
export interface Banner {
	type: "banner";
	id?: string;
	src?: string;
	tone?: "mint" | "lemon" | "lilac" | "pink" | "sky" | "muted" | "danger";
	children: Node[];
}

/** Avatar 是头像，没有图片时用名字的第一个字。 */
export interface Avatar {
	type: "avatar";
	name: string;
	src?: string;
	size?: "s" | "m" | "l";
}

/** Icon 是一个图标，Name 与后台图标的名称相同。 */
export interface Icon {
	type: "icon";
	name: string;
	tone?: "mint" | "lemon" | "lilac" | "pink" | "sky" | "muted" | "danger";
}

/** Audio 是音频播放器，既可以播放实际音频（Src），也可以作为歌单或语音试听的控制条。 */
export interface Audio {
	type: "audio";
	id?: string;
	title: string;
	subtitle?: string;
	src?: string;
	cover?: string;
	/** Duration 和 Position 单位都是秒；有 Src 且浏览器读到音频时长时以实际播放为准。 */
	duration?: number;
	position?: number;
	playing?: boolean;
	tone?: "mint" | "lemon" | "lilac" | "pink" | "sky" | "muted" | "danger";
	on_play?: Action;
	on_pause?: Action;
	on_prev?: Action;
	on_next?: Action;
}

/** List 是一列数据，更多的要分页。 */
export interface List {
	type: "list";
	id: string;
	items: ListItem[];
	/** Param 不为空时点一行就选中它，选中的 Key 写进地址里的这个参数。 */
	param?: string;
	selected?: string;
	numbered?: boolean;
	/** Order 不为空时可以拖动排序，放下后执行它，Args 里加上 key 和 before（排在谁前面，空表示最后）。 */
	order?: Action;
	/** Bulk 不为空时可以多选，执行时 Args 里加上 keys。 */
	bulk?: MenuItem[];
	page?: Paging;
	/** Empty 在没有数据时显示。 */
	empty?: Node[];
}

/** ListItem 是列表里的一行。 */
export interface ListItem {
	key: string;
	title: string;
	text?: string;
	/** Lead 放在最前面，例如头像或封面；Trail 放在最后，例如时间或按钮。 */
	lead?: Node[];
	trail?: Node[];
	/** Group 与上一行不同时，前面先显示它，例如“今天”。 */
	group?: string;
	/** Unread 加重标题并加一个点。 */
	unread?: boolean;
	action?: Action;
	menu?: MenuItem[];
}

/** Table 是表格，手机上每行变成一块。 */
export interface Table {
	type: "table";
	id: string;
	columns: Column[];
	rows: TableRow[];
	/** Selected 是选中的一行的 Key，不写时按地址判断：点了会把地址改成现在这样的一行就是选中的。 */
	selected?: string;
	/** Param 不为空时可以排序，点列名后写进地址，值是列的 Key，前面加连字符表示从大到小。 */
	param?: string;
	sort?: string;
	bulk?: MenuItem[];
	page?: Paging;
	empty?: Node[];
}

/** Column 是表格的一列。 */
export interface Column {
	key: string;
	title: string;
	width?: "s" | "m" | "l" | "fill";
	/** Number 靠右对齐，数字等宽。 */
	number?: boolean;
	sort?: boolean;
}

/** TableRow 是表格的一行，Cells 与列一一对应。 */
export interface TableRow {
	key: string;
	cells: Node[];
	action?: Action;
	menu?: MenuItem[];
}

/** Tree 是可以逐级展开的目录，选中后改动地址里的 Param。 */
export interface Tree {
	type: "tree";
	id: string;
	param: string;
	value?: string;
	branches: Branch[];
}

/** Branch 是目录里的一项。 */
export interface Branch {
	key: string;
	text: string;
	icon?: string;
	src?: string;
	count?: number;
	/** Open 表示一开始就展开。 */
	open?: boolean;
	branches?: Branch[];
}

/** Timeline 是按时间排列的动态。 */
export interface Timeline {
	type: "timeline";
	id: string;
	items: Moment[];
	page?: Paging;
	empty?: Node[];
}

/** Moment 是一条动态。 */
export interface Moment {
	key: string;
	/** At 是 RFC 3339 格式的时间，显示成“20 分钟前”。 */
	at?: string;
	title: string;
	lead?: Node[];
	menu?: MenuItem[];
	children?: Node[];
}

/** Calendar 是一个月的日历，点一天后改动地址里的 Param。日期写成 2026-12-27，翻到别的月份时只写 2026-11。 */
export interface Calendar {
	type: "calendar";
	id: string;
	param: string;
	/** Month 是显示的月份，例如 2026-12。 */
	month: string;
	value?: string;
	marks?: DayMark[];
}

/** DayMark 是日历上某一天的记号。 */
export interface DayMark {
	date: string;
	text?: string;
	tone?: "mint" | "lemon" | "lilac" | "pink" | "sky" | "muted" | "danger";
}

/** Chart 是图表，颜色由 MofuBot 决定。 */
export interface Chart {
	type: "chart";
	id?: string;
	kind: "line" | "bar" | "area" | "pie";
	labels: string[];
	series: Series[];
	unit?: string;
	/** Summary 用一句话说明图里的结论，给读屏用。 */
	summary: string;
}

/** Series 是图表里的一组数，与 Labels 一一对应。 */
export interface Series {
	name: string;
	values: number[];
}

/** Stat 是一个数字和它的说明。 */
export interface Stat {
	type: "stat";
	id?: string;
	value: string;
	label: string;
	/** Note 例如“比昨天多 3”。 */
	note?: string;
	tone?: "mint" | "lemon" | "lilac" | "pink" | "sky" | "muted" | "danger";
}

/** Progress 是进度，Value 在 0 到 1 之间。 */
export interface Progress {
	type: "progress";
	id?: string;
	value: number;
	/** Label 只给读屏用，看得见的说明写在旁边，或者 Start 和 End 里。 */
	label: string;
	start?: string;
	end?: string;
	/** Seconds 不为 0 时，浏览器自己让进度往前走，走完全程要这么多秒，适合播放进度。 */
	seconds?: number;
	tone?: "mint" | "lemon" | "lilac" | "pink" | "sky" | "muted" | "danger";
}

/** Tag 是一个状态。 */
export interface Tag {
	type: "tag";
	id?: string;
	text: string;
	tone?: "mint" | "lemon" | "lilac" | "pink" | "sky" | "muted" | "danger";
}

/** Form 是表单，没提交的内容由浏览器保管，局部更新不会冲掉。 */
export interface Form {
	type: "form";
	id: string;
	children: Node[];
	/** Submit 是按回车或点主按钮时做的事，不用再写 Action.Form。 */
	submit?: Action;
	label?: string;
}

/** Field 是表单里的一项。 */
export interface Field {
	type: "field";
	key: string;
	kind: "text" | "secret" | "long" | "number" | "boolean" | "select" | "multi" | "date" | "time" | "datetime" | "color" | "file";
	/** Label 一直显示，Help 收在问号里。 */
	label: string;
	help?: string;
	note?: string;
	placeholder?: string;
	value?: unknown;
	options?: Option[];
	required?: boolean;
	min?: number;
	max?: number;
	/** Accept 是可以上传的类型，例如 image/*。 */
	accept?: string;
	/** When 不满足时这一项不显示，也不提交。 */
	when?: When;
	/** Change 在改动后执行，用来联动其他项，带上整张表单。 */
	change?: Action;
}

/** When 是显示的条件：同一张表单里 Key 的值是 In 里的一个。 */
export interface When {
	key: string;
	in: unknown[];
}

/** Search 是搜索框，停下输入后改动地址里的 Param。 */
export interface Search {
	type: "search";
	id: string;
	param: string;
	value?: string;
	placeholder?: string;
}

/** Filter 是一组筛选，选中后改动地址里的 Param，Multi 时用逗号分开。 */
export interface Filter {
	type: "filter";
	id: string;
	param: string;
	label: string;
	value?: string;
	options: Option[];
	multi?: boolean;
}

/** Button 是按钮。Look 默认是 plain，一屏里最多一个 primary。 */
export interface Button {
	type: "button";
	id: string;
	label: string;
	icon?: string;
	/** Bare 只显示图标，Label 用作说明。 */
	bare?: boolean;
	look?: "primary" | "plain" | "quiet" | "danger";
	action: Action;
	disabled?: boolean;
	/** Why 说明为什么不能点。 */
	why?: string;
}

/** Toggle 是一个马上生效的开关，适合放在列表和表格的一行里。拨动后执行 Action，Args 里加上 value。 */
export interface Toggle {
	type: "toggle";
	id: string;
	/** Label 只给读屏用，看得见的说明写在旁边。 */
	label: string;
	value: boolean;
	action: Action;
}

/** Menu 是点开的一列操作。 */
export interface Menu {
	type: "menu";
	id: string;
	label: string;
	icon?: string;
	items: MenuItem[];
}

/** MenuItem 是菜单里的一项。 */
export interface MenuItem {
	label: string;
	icon?: string;
	danger?: boolean;
	action: Action;
}

/** Dialog 是弹窗，由 Action.Open 打开。 */
export interface Dialog {
	type: "dialog";
	id: string;
	title: string;
	width?: "s" | "m" | "l";
	children: Node[];
	footer?: Node[];
}

/** Drawer 是从边上拉出来的一层，手机上从底部拉起。 */
export interface Drawer {
	type: "drawer";
	id: string;
	title: string;
	children: Node[];
	footer?: Node[];
}

/** Popover 是一个按钮和点开的一小块内容。 */
export interface Popover {
	type: "popover";
	id: string;
	label: string;
	icon?: string;
	children: Node[];
}

/** Empty 说明这里为什么是空的，以及接下来可以做什么。 */
export interface Empty {
	type: "empty";
	title: string;
	text?: string;
	icon?: string;
	children?: Node[];
}

/** Failed 说明哪里出错了，Retry 是重试。只有一部分内容出错时用它，整个界面打不开时直接返回错误。 */
export interface Failed {
	type: "failed";
	title: string;
	text?: string;
	retry?: Action;
}

/** Loading 占住还没有取到的内容的位置，取到后用推送换掉它。 */
export interface Loading {
	type: "loading";
	id: string;
	lines?: number;
}

/** Job 是正在后台进行的事，Value 为负数表示不知道进度。 */
export interface Job {
	type: "job";
	id: string;
	label: string;
	value: number;
	note?: string;
	state?: "running" | "done" | "failed";
	stop?: Action;
}

/** View 是整个界面。 */
export interface View {
	title?: string;
	/** Nav 是应用里的几个部分，手机上排在底部。只用在 app。 */
	nav?: NavItem[];
	/** Tools 显示在最上面一行的右边，例如搜索。只用在 app。 */
	tools?: Node[];
	/** Tone 是整页的底色，Dots 加上圆点。只用在有自己网页的 app，后台里不变。 */
	tone?: "mint" | "lemon" | "lilac" | "pink" | "sky" | "muted";
	dots?: boolean;
	children: Node[];
	/** Refresh 是多少秒后重新索取，0 表示不自动刷新，最短 5 秒。能推送时不要用它。 */
	refresh?: number;
}

/** NavItem 是应用的一个部分，To 是它的路径。现在的路径在它下面时显示成选中，几个都符合时取最长的。 */
export interface NavItem {
	label: string;
	to: string;
	icon?: string;
}

/** Action 是点下之后做什么，Do、To、Href、Set、Open 里只写一项。 */
export interface Action {
	/** Do 交给插件的 Act 处理，Args 一起带上。 */
	do?: string;
	args?: Record<string, unknown>;
	/** Form 是要一起提交的表单的 ID，填得不对时不提交。 */
	form?: string;
	/** To 换到界面里的另一个路径，例如 /show/42。 */
	to?: string;
	/** Href 打开外面的 https 网址，打开前会显示域名。 */
	href?: string;
	/** Set 改动地址里的参数，空字符串表示去掉。 */
	set?: Record<string, string>;
	/** Open 打开同一棵树里的 Dialog 或 Drawer。 */
	open?: string;
	/** Confirm 先问一遍再执行。 */
	confirm?: Confirm;
}

/** Confirm 是执行之前问的话。 */
export interface Confirm {
	title: string;
	text?: string;
	/** Label 是同意的按钮，写清做什么，例如“删除 3 条”。 */
	label: string;
	danger?: boolean;
}

/** Option 是一个可以选的值。 */
export interface Option {
	value: string;
	label: string;
	/** Big 是名称下面的大字，只在 Tabs 的 days 里显示，例如几号。 */
	big?: string;
	/** Note 是跟在后面的小字，例如数量。 */
	note?: string;
}

/** Paging 说明列表的分页，翻页时改动地址里的 Param。 */
export interface Paging {
	param: string;
	/** Prev 和 Next 是上一页、下一页的值，空的不能翻。 */
	prev?: string;
	next?: string;
	/** Note 例如“第 2 页，共 5 页”。 */
	note?: string;
}

/** Op 是一处局部更新。 */
export interface Op {
	op: "replace" | "remove" | "append" | "prepend";
	id: string;
	nodes?: Node[];
}

/** Toast 是一句提示，Tone 为空时是普通的提示。 */
export interface Toast {
	text: string;
	tone?: "mint" | "lemon" | "lilac" | "pink" | "sky" | "muted" | "danger";
}

/** Reply 是一次操作的结果，几项可以同时写。全部为空表示没有变化。 */
export interface Reply {
	ops?: Op[];
	/** View 换掉整个界面。 */
	view?: View;
	toast?: Toast;
	/** To 换到另一个路径，Reload 按现在的地址重新索取。 */
	to?: string;
	reload?: boolean;
	/** Close 关掉这个 ID 的 Dialog 或 Drawer。 */
	close?: string;
	/** Errors 是表单里各项的错误，键是 Field 的 Key。有错误时填的内容会留着。 */
	errors?: Record<string, string>;
}

/** UIInfo 是清单里的一个界面。 */
export interface UIInfo {
	/** ID 由小写字母、数字和连字符组成，会出现在地址里。 */
	id: string;
	at: "settings" | "app" | "overview.card" | "robot.tab" | "chat.toolbar" | "message.menu";
	/** Audience 是给谁看，只有 AtApp 四种都行，AtToolbar 和 AtMessage 给用户，其余给管理员。 */
	audience: "admin" | "user" | "site" | "room";
	/** View 是怎么显示，不写时是组件树。 */
	view?: "tree" | "app";
	/** Entry 是 ViewApp 的网页，在 web 文件夹里的位置，不写时是 index.html。 */
	entry?: string;
	title: string;
	/** Locales 是标题的其他写法。 */
	locales?: Record<string, string>;
	icon?: string;
}

/** Viewer 是正在看界面的人，由 MofuBot 认证后填写。 */
export interface Viewer {
	audience: "admin" | "user" | "site" | "room";
	/** SiteID 和 UserID 在 ForAdmin 时为空。UserID 与 Scope.Speaker 相同，命令和界面用的是同一份数据。 */
	site_id?: string;
	user_id?: string;
	name?: string;
	/** Admin 表示是网站管理员。 */
	admin?: boolean;
	/** RoomID 和 RoomName 只在 ForRoom 时有，Manage 表示能管理这个聊天室，例如群主和管理员。 */
	room_id?: string;
	room_name?: string;
	manage?: boolean;
}

/** Route 是界面里的位置，可以收藏、分享和返回。选中的、筛选的和翻到的页都在 Query 里。 */
export interface Route {
	/** Path 以 / 开头。 */
	path: string;
	query?: Record<string, string>;
}

/** UIRequest 是 ui/open 和 ui/act 的参数。处理需要的都在里面，不要用进程里的变量记住谁选了什么。 */
export interface UIRequest {
	ui: string;
	/** Instance 是这一次打开，关掉再开会变，推送时用它指明更新哪一个。 */
	instance: string;
	viewer: Viewer;
	/** Lang 是界面的语言，zh、en 或 ja。 */
	lang: string;
	route: Route;
	/** Context 是位置给的内容，见各个 At。 */
	context?: Record<string, string>;
	/** Action 和 Args 来自被点的操作，Form 是一起提交的表单。 */
	action?: string;
	args?: Record<string, unknown>;
	form?: Record<string, unknown>;
	/** Files 是表单里上传的文件，Form 里对应的那一项是它的 ID。需要 uploads 权限。 */
	files?: Upload[];
	/** Call 的用法见 Scope.Call。 */
	call?: string;
}

/** Upload 是上传的文件。MofuBot 一天后删掉它，要留下的挪到自己的文件夹。 */
export interface Upload {
	id: string;
	name: string;
	size: number;
	/** Path 是文件所在的位置。 */
	path: string;
}

/** AppRequest 是 app/call 的参数，由独立前端用 host.call 发来。Viewer 由 MofuBot 填写，前端改不了。 */
export interface AppRequest {
	ui: string;
	instance: string;
	viewer: Viewer;
	lang: string;
	/** Context 是界面所在的地方，和 UIRequest.Context 相同。 */
	context?: Record<string, string>;
	/** Method 由插件自己起名，例如 queue/add。Params 不可信，要检查。 */
	method: string;
	params?: unknown;
	/** Files 是 Params 里提到的文件，前端用 host.upload 得到编号。需要 uploads 权限。 */
	files?: Upload[];
	/** Call 的用法见 Scope.Call。 */
	call?: string;
}

/** HostLinkParams 是 host/link 的参数，Call 由 SDK 填写。 */
export interface HostLinkParams {
	ui: string;
	route: Route;
	call: string;
}

/** HostLinkResult 是能打开应用的网址。 */
export interface HostLinkResult {
	url: string;
}

/** UICloseParams 是 ui/close 通知的参数。 */
export interface UICloseParams {
	ui: string;
	instance: string;
}

/** UIPushParams 是 ui/push 的参数。Instance 和 UI 二选一：前者更新一个，后者更新它所有打开的实例。 */
export interface UIPushParams {
	instance?: string;
	ui?: string;
	/** SiteID、UserID 和 RoomID 与 UI 一起用，只更新这个人或这个聊天室的，留空时更新所有人的。 */
	site_id?: string;
	user_id?: string;
	room_id?: string;
	/** Ops 是局部更新。Reload 让界面自己重新索取，更新多人时用它，免得把一个人的数据推给别人。 */
	ops?: Op[];
	reload?: boolean;
	/** Event 是告诉独立前端发生了什么，它用 host.on 接收，Data 是内容。组件树的界面没有它。 */
	event?: string;
	data?: unknown;
}

/** UIPushResult 说明更新了几个打开的界面。 */
export interface UIPushResult {
	reached: number;
}

/** 组件树的一个节点，用 `type` 区分。 */
export type Node =
	| Audio
	| Avatar
	| Banner
	| Breadcrumbs
	| Button
	| Calendar
	| Chart
	| Container
	| Dialog
	| Drawer
	| Empty
	| Failed
	| Field
	| Filter
	| Form
	| Gallery
	| Grid
	| Heading
	| Icon
	| Image
	| Job
	| Link
	| List
	| Loading
	| Markdown
	| Menu
	| Popover
	| Press
	| Progress
	| Row
	| Search
	| Sidebar
	| Split
	| Stack
	| Stat
	| Table
	| Tabs
	| Tag
	| Text
	| Timeline
	| Toggle
	| Tree;
