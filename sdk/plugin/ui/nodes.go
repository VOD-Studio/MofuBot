package ui

// Source 是图片或音频的地址，有三种写法：
//
//   - asset:cover.png 是安装包里 web 文件夹的文件
//   - remote:https://… 是外面的图片或音频，由 MofuBot 取来再给访客，访客不会直接连到那里
//   - data:image/… 或 data:audio/… 直接写内容，最长 256 KB
type Source string

// ---- 布局 ----

// Stack 从上到下排列。
type Stack struct {
	ID       string `json:"id,omitempty"`
	Gap      string `json:"gap,omitempty" enum:"none,xs,s,m,l,xl"`
	Align    string `json:"align,omitempty" enum:"start,center,end,stretch"`
	Children Nodes  `json:"children"`
}

// Row 从左到右排列，Wrap 让放不下的换行。
type Row struct {
	ID       string `json:"id,omitempty"`
	Gap      string `json:"gap,omitempty" enum:"none,xs,s,m,l,xl"`
	Align    string `json:"align,omitempty" enum:"start,center,end,stretch"`
	Justify  string `json:"justify,omitempty" enum:"start,center,end,between"`
	Wrap     bool   `json:"wrap,omitempty"`
	Children Nodes  `json:"children"`
}

// Grid 是等宽的格子，列数随宽度变化。
type Grid struct {
	ID string `json:"id,omitempty"`
	// Min 是一格最窄多宽，poster 适合 2:3 的海报，手机上排两列。
	Min string `json:"min,omitempty" enum:"xs,s,m,l,poster"`
	// Columns 是最多几列，0 表示能排几列就几列。
	Columns  int    `json:"columns,omitempty"`
	Gap      string `json:"gap,omitempty" enum:"none,xs,s,m,l,xl"`
	Children Nodes  `json:"children"`
}

// Split 把界面分成并排的几栏，每栏各自滚动。
type Split struct {
	ID    string `json:"id" ui:"id"`
	Panes []Pane `json:"panes"`
	// Narrow 是窄屏时怎么办：drill 一次只看一栏，逐级进入和返回；tabs 换成标签；stack 上下排。
	Narrow string `json:"narrow,omitempty" enum:"drill,tabs,stack"`
	// Active 是窄屏时先看哪一栏，从 0 开始。
	Active int `json:"active,omitempty"`
}

// Pane 是 Split 的一栏。
type Pane struct {
	Title string `json:"title,omitempty"`
	Width string `json:"width,omitempty" enum:"s,m,l,fill"`
	// Back 是 drill 时返回上一栏所做的事，不写时只在浏览器里返回。
	Back *Action `json:"back,omitempty"`
	// Head 和 Foot 固定在这一栏的上面和下面，不跟着滚动。放标题、筛选和要一直能点的按钮，不要太高。
	Head     Nodes `json:"head,omitempty"`
	Children Nodes `json:"children"`
	Foot     Nodes `json:"foot,omitempty"`
}

// Sidebar 是一条固定的边栏和旁边的内容。
type Sidebar struct {
	ID string `json:"id" ui:"id"`
	// End 放在右边。
	End  bool  `json:"end,omitempty"`
	Side Nodes `json:"side"`
	// Foot 固定在边栏的下面，不跟着滚动。
	Foot Nodes `json:"foot,omitempty"`
	// Narrow 是窄屏时边栏怎么办：drawer 收进抽屉，top 放到内容上面。
	Narrow string `json:"narrow,omitempty" enum:"drawer,top"`
	// Label 是打开抽屉的按钮的文字。
	Label    string `json:"label,omitempty"`
	Children Nodes  `json:"children"`
}

// Container 限制内容的宽度，或垫上底色。Surface 写 dots 是带圆点和胶带的操作区，一屏最多放一个。
type Container struct {
	ID       string `json:"id,omitempty"`
	Width    string `json:"width,omitempty" enum:"s,m,l,fill"`
	Surface  string `json:"surface,omitempty" enum:"plain,card,sunken,dots"`
	Tone     string `json:"tone,omitempty" enum:"mint,lemon,lilac,pink,sky,muted,danger"`
	Children Nodes  `json:"children"`
}

// Press 让里面的内容整块可以点，适合海报和卡片。Label 给读屏用。
type Press struct {
	ID       string `json:"id" ui:"id"`
	Label    string `json:"label" ui:"required"`
	Action   Action `json:"action"`
	Children Nodes  `json:"children"`
}

// ---- 导航 ----

// Tabs 是一排互斥的选项，选中后改动地址里的 Param。
type Tabs struct {
	ID    string   `json:"id" ui:"id"`
	Param string   `json:"param" ui:"required"`
	Value string   `json:"value"`
	Items []Option `json:"items"`
	// Look 默认是 pill；days 排成一整行，适合星期和日期；line 更轻，放在内容中间。
	Look string `json:"look,omitempty" enum:"pill,days,line"`
}

// Breadcrumbs 是走到这里的路径。
type Breadcrumbs struct {
	Items []Crumb `json:"items"`
}

// Crumb 是路径里的一级，最后一级不写 To。
type Crumb struct {
	Text string `json:"text"`
	To   string `json:"to,omitempty"`
}

// Link 是一段可以点的文字。
type Link struct {
	Text   string `json:"text"`
	Action Action `json:"action"`
}

// ---- 内容 ----

// Text 是一段文字，不解释任何标记。
type Text struct {
	ID    string `json:"id,omitempty"`
	Text  string `json:"text"`
	Style string `json:"style,omitempty" enum:"body,title,note,mono"`
	Tone  string `json:"tone,omitempty" enum:"mint,lemon,lilac,pink,sky,muted,danger"`
	// Lines 是最多几行，多的省略。
	Lines int `json:"lines,omitempty"`
}

// Heading 是标题，Level 从 1 到 3。
type Heading struct {
	ID    string `json:"id,omitempty"`
	Text  string `json:"text"`
	Level int    `json:"level,omitempty"`
}

// Markdown 是带格式的长文，里面的 HTML 当作普通文字，图片只认 Source 的写法。
type Markdown struct {
	ID   string `json:"id,omitempty"`
	Text string `json:"text"`
	// Reading 用适合长时间阅读的字号和行距。
	Reading bool `json:"reading,omitempty"`
}

// Image 是一张图片。Alt 给读屏用，纯装饰的写空字符串。
type Image struct {
	ID    string `json:"id,omitempty"`
	Src   Source `json:"src"`
	Alt   string `json:"alt"`
	Ratio string `json:"ratio,omitempty" enum:"1:1,2:3,3:4,4:3,16:9,21:9"`
	// Contain 显示完整的图片，不裁剪。
	Contain bool `json:"contain,omitempty"`
	// Preview 点一下看大图。
	Preview bool `json:"preview,omitempty"`
	// Top 贴在图片上沿，第一项靠左，其余靠右，适合时间和“有新的”这样的标签。
	Top Nodes `json:"top,omitempty"`
	// Corner 放在图片右下角，适合一个只有图标的按钮。
	Corner Nodes `json:"corner,omitempty"`
}

// Gallery 是一组图片，点开可以逐张看。
type Gallery struct {
	ID     string  `json:"id" ui:"id"`
	Images []Image `json:"images"`
}

// Banner 是横幅，图片铺满，内容放在上面。
type Banner struct {
	ID       string `json:"id,omitempty"`
	Src      Source `json:"src,omitempty"`
	Tone     string `json:"tone,omitempty" enum:"mint,lemon,lilac,pink,sky,muted,danger"`
	Children Nodes  `json:"children"`
}

// Avatar 是头像，没有图片时用名字的第一个字。
type Avatar struct {
	Name string `json:"name"`
	Src  Source `json:"src,omitempty"`
	Size string `json:"size,omitempty" enum:"s,m,l"`
}

// Icon 是一个图标，Name 与后台图标的名称相同。
type Icon struct {
	Name string `json:"name" ui:"required"`
	Tone string `json:"tone,omitempty" enum:"mint,lemon,lilac,pink,sky,muted,danger"`
}

// Audio 是音频播放器，既可以播放实际音频（Src），也可以作为歌单或语音试听的控制条。
type Audio struct {
	ID       string `json:"id,omitempty"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Src      Source `json:"src,omitempty"`
	Cover    Source `json:"cover,omitempty"`
	// Duration 和 Position 单位都是秒；有 Src 且浏览器读到音频时长时以实际播放为准。
	Duration int     `json:"duration,omitempty"`
	Position int     `json:"position,omitempty"`
	Playing  bool    `json:"playing,omitempty"`
	Tone     string  `json:"tone,omitempty" enum:"mint,lemon,lilac,pink,sky,muted,danger"`
	OnPlay   *Action `json:"on_play,omitempty"`
	OnPause  *Action `json:"on_pause,omitempty"`
	OnPrev   *Action `json:"on_prev,omitempty"`
	OnNext   *Action `json:"on_next,omitempty"`
}

// ---- 数据 ----

// List 是一列数据，更多的要分页。
type List struct {
	ID    string     `json:"id" ui:"id"`
	Items []ListItem `json:"items"`
	// Param 不为空时点一行就选中它，选中的 Key 写进地址里的这个参数。
	Param    string `json:"param,omitempty"`
	Selected string `json:"selected,omitempty"`
	Numbered bool   `json:"numbered,omitempty"`
	// Order 不为空时可以拖动排序，放下后执行它，Args 里加上 key 和 before（排在谁前面，空表示最后）。
	Order *Action `json:"order,omitempty"`
	// Bulk 不为空时可以多选，执行时 Args 里加上 keys。
	Bulk []MenuItem `json:"bulk,omitempty"`
	Page *Paging    `json:"page,omitempty"`
	// Empty 在没有数据时显示。
	Empty Nodes `json:"empty,omitempty"`
}

// ListItem 是列表里的一行。
type ListItem struct {
	Key   string `json:"key" ui:"required"`
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	// Lead 放在最前面，例如头像或封面；Trail 放在最后，例如时间或按钮。
	Lead  Nodes `json:"lead,omitempty"`
	Trail Nodes `json:"trail,omitempty"`
	// Group 与上一行不同时，前面先显示它，例如“今天”。
	Group string `json:"group,omitempty"`
	// Unread 加重标题并加一个点。
	Unread bool       `json:"unread,omitempty"`
	Action *Action    `json:"action,omitempty"`
	Menu   []MenuItem `json:"menu,omitempty"`
}

// Table 是表格，手机上每行变成一块。
type Table struct {
	ID      string     `json:"id" ui:"id"`
	Columns []Column   `json:"columns"`
	Rows    []TableRow `json:"rows"`
	// Selected 是选中的一行的 Key，不写时按地址判断：点了会把地址改成现在这样的一行就是选中的。
	Selected string `json:"selected,omitempty"`
	// Param 不为空时可以排序，点列名后写进地址，值是列的 Key，前面加连字符表示从大到小。
	Param string     `json:"param,omitempty"`
	Sort  string     `json:"sort,omitempty"`
	Bulk  []MenuItem `json:"bulk,omitempty"`
	Page  *Paging    `json:"page,omitempty"`
	Empty Nodes      `json:"empty,omitempty"`
}

// Column 是表格的一列。
type Column struct {
	Key   string `json:"key" ui:"required"`
	Title string `json:"title"`
	Width string `json:"width,omitempty" enum:"s,m,l,fill"`
	// Number 靠右对齐，数字等宽。
	Number bool `json:"number,omitempty"`
	Sort   bool `json:"sort,omitempty"`
}

// TableRow 是表格的一行，Cells 与列一一对应。
type TableRow struct {
	Key    string     `json:"key" ui:"required"`
	Cells  Nodes      `json:"cells"`
	Action *Action    `json:"action,omitempty"`
	Menu   []MenuItem `json:"menu,omitempty"`
}

// Tree 是可以逐级展开的目录，选中后改动地址里的 Param。
type Tree struct {
	ID       string   `json:"id" ui:"id"`
	Param    string   `json:"param" ui:"required"`
	Value    string   `json:"value,omitempty"`
	Branches []Branch `json:"branches"`
}

// Branch 是目录里的一项。
type Branch struct {
	Key   string `json:"key" ui:"required"`
	Text  string `json:"text"`
	Icon  string `json:"icon,omitempty"`
	Src   Source `json:"src,omitempty"`
	Count int    `json:"count,omitempty"`
	// Open 表示一开始就展开。
	Open     bool     `json:"open,omitempty"`
	Branches []Branch `json:"branches,omitempty"`
}

// Timeline 是按时间排列的动态。
type Timeline struct {
	ID    string   `json:"id" ui:"id"`
	Items []Moment `json:"items"`
	Page  *Paging  `json:"page,omitempty"`
	Empty Nodes    `json:"empty,omitempty"`
}

// Moment 是一条动态。
type Moment struct {
	Key string `json:"key" ui:"required"`
	// At 是 RFC 3339 格式的时间，显示成“20 分钟前”。
	At       string     `json:"at,omitempty"`
	Title    string     `json:"title"`
	Lead     Nodes      `json:"lead,omitempty"`
	Menu     []MenuItem `json:"menu,omitempty"`
	Children Nodes      `json:"children,omitempty"`
}

// Calendar 是一个月的日历，点一天后改动地址里的 Param。日期写成 2026-12-27，翻到别的月份时只写 2026-11。
type Calendar struct {
	ID    string `json:"id" ui:"id"`
	Param string `json:"param" ui:"required"`
	// Month 是显示的月份，例如 2026-12。
	Month string    `json:"month" ui:"required"`
	Value string    `json:"value,omitempty"`
	Marks []DayMark `json:"marks,omitempty"`
}

// DayMark 是日历上某一天的记号。
type DayMark struct {
	Date string `json:"date"`
	Text string `json:"text,omitempty"`
	Tone string `json:"tone,omitempty" enum:"mint,lemon,lilac,pink,sky,muted,danger"`
}

// Chart 是图表，颜色由 MofuBot 决定。
type Chart struct {
	ID     string   `json:"id,omitempty"`
	Kind   string   `json:"kind" enum:"line,bar,area,pie" ui:"required"`
	Labels []string `json:"labels"`
	Series []Series `json:"series"`
	Unit   string   `json:"unit,omitempty"`
	// Summary 用一句话说明图里的结论，给读屏用。
	Summary string `json:"summary" ui:"required"`
}

// Series 是图表里的一组数，与 Labels 一一对应。
type Series struct {
	Name   string    `json:"name"`
	Values []float64 `json:"values"`
}

// Stat 是一个数字和它的说明。
type Stat struct {
	ID    string `json:"id,omitempty"`
	Value string `json:"value"`
	Label string `json:"label"`
	// Note 例如“比昨天多 3”。
	Note string `json:"note,omitempty"`
	Tone string `json:"tone,omitempty" enum:"mint,lemon,lilac,pink,sky,muted,danger"`
}

// Progress 是进度，Value 在 0 到 1 之间。
type Progress struct {
	ID    string  `json:"id,omitempty"`
	Value float64 `json:"value"`
	// Label 只给读屏用，看得见的说明写在旁边，或者 Start 和 End 里。
	Label string `json:"label"`
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
	// Seconds 不为 0 时，浏览器自己让进度往前走，走完全程要这么多秒，适合播放进度。
	Seconds float64 `json:"seconds,omitempty"`
	Tone    string  `json:"tone,omitempty" enum:"mint,lemon,lilac,pink,sky,muted,danger"`
}

// Tag 是一个状态。
type Tag struct {
	ID   string `json:"id,omitempty"`
	Text string `json:"text"`
	Tone string `json:"tone,omitempty" enum:"mint,lemon,lilac,pink,sky,muted,danger"`
}

// ---- 输入 ----

// Form 是表单，没提交的内容由浏览器保管，局部更新不会冲掉。
type Form struct {
	ID       string `json:"id" ui:"id"`
	Children Nodes  `json:"children"`
	// Submit 是按回车或点主按钮时做的事，不用再写 Action.Form。
	Submit *Action `json:"submit,omitempty"`
	Label  string  `json:"label,omitempty"`
}

// Field 是表单里的一项。
type Field struct {
	Key  string `json:"key" ui:"required"`
	Kind string `json:"kind" enum:"text,secret,long,number,boolean,select,multi,date,time,datetime,color,file" ui:"required"`
	// Label 一直显示，Help 收在问号里。
	Label       string   `json:"label" ui:"required"`
	Help        string   `json:"help,omitempty"`
	Note        string   `json:"note,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Value       any      `json:"value,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	// Accept 是可以上传的类型，例如 image/*。
	Accept string `json:"accept,omitempty"`
	// When 不满足时这一项不显示，也不提交。
	When *When `json:"when,omitempty"`
	// Change 在改动后执行，用来联动其他项，带上整张表单。
	Change *Action `json:"change,omitempty"`
}

// When 是显示的条件：同一张表单里 Key 的值是 In 里的一个。
type When struct {
	Key string `json:"key" ui:"required"`
	In  []any  `json:"in"`
}

// Search 是搜索框，停下输入后改动地址里的 Param。
type Search struct {
	ID          string `json:"id" ui:"id"`
	Param       string `json:"param" ui:"required"`
	Value       string `json:"value,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
}

// Filter 是一组筛选，选中后改动地址里的 Param，Multi 时用逗号分开。
type Filter struct {
	ID      string   `json:"id" ui:"id"`
	Param   string   `json:"param" ui:"required"`
	Label   string   `json:"label" ui:"required"`
	Value   string   `json:"value,omitempty"`
	Options []Option `json:"options"`
	Multi   bool     `json:"multi,omitempty"`
}

// ---- 操作 ----

// Button 是按钮。Look 默认是 plain，一屏里最多一个 primary。
type Button struct {
	ID    string `json:"id" ui:"id"`
	Label string `json:"label" ui:"required"`
	Icon  string `json:"icon,omitempty"`
	// Bare 只显示图标，Label 用作说明。
	Bare     bool   `json:"bare,omitempty"`
	Look     string `json:"look,omitempty" enum:"primary,plain,quiet,danger"`
	Action   Action `json:"action"`
	Disabled bool   `json:"disabled,omitempty"`
	// Why 说明为什么不能点。
	Why string `json:"why,omitempty"`
}

// Toggle 是一个马上生效的开关，适合放在列表和表格的一行里。拨动后执行 Action，Args 里加上 value。
type Toggle struct {
	ID string `json:"id" ui:"id"`
	// Label 只给读屏用，看得见的说明写在旁边。
	Label  string `json:"label" ui:"required"`
	Value  bool   `json:"value"`
	Action Action `json:"action"`
}

// Menu 是点开的一列操作。
type Menu struct {
	ID    string     `json:"id" ui:"id"`
	Label string     `json:"label" ui:"required"`
	Icon  string     `json:"icon,omitempty"`
	Items []MenuItem `json:"items"`
}

// MenuItem 是菜单里的一项。
type MenuItem struct {
	Label  string `json:"label" ui:"required"`
	Icon   string `json:"icon,omitempty"`
	Danger bool   `json:"danger,omitempty"`
	Action Action `json:"action"`
}

// Dialog 是弹窗，由 Action.Open 打开。
type Dialog struct {
	ID       string `json:"id" ui:"id"`
	Title    string `json:"title" ui:"required"`
	Width    string `json:"width,omitempty" enum:"s,m,l"`
	Children Nodes  `json:"children"`
	Footer   Nodes  `json:"footer,omitempty"`
}

// Drawer 是从边上拉出来的一层，手机上从底部拉起。
type Drawer struct {
	ID       string `json:"id" ui:"id"`
	Title    string `json:"title" ui:"required"`
	Children Nodes  `json:"children"`
	Footer   Nodes  `json:"footer,omitempty"`
}

// Popover 是一个按钮和点开的一小块内容。
type Popover struct {
	ID       string `json:"id" ui:"id"`
	Label    string `json:"label" ui:"required"`
	Icon     string `json:"icon,omitempty"`
	Children Nodes  `json:"children"`
}

// ---- 状态 ----

// Empty 说明这里为什么是空的，以及接下来可以做什么。
type Empty struct {
	Title    string `json:"title" ui:"required"`
	Text     string `json:"text,omitempty"`
	Icon     string `json:"icon,omitempty"`
	Children Nodes  `json:"children,omitempty"`
}

// Failed 说明哪里出错了，Retry 是重试。只有一部分内容出错时用它，整个界面打不开时直接返回错误。
type Failed struct {
	Title string  `json:"title" ui:"required"`
	Text  string  `json:"text,omitempty"`
	Retry *Action `json:"retry,omitempty"`
}

// Loading 占住还没有取到的内容的位置，取到后用推送换掉它。
type Loading struct {
	ID    string `json:"id" ui:"id"`
	Lines int    `json:"lines,omitempty"`
}

// Job 是正在后台进行的事，Value 为负数表示不知道进度。
type Job struct {
	ID    string  `json:"id" ui:"id"`
	Label string  `json:"label" ui:"required"`
	Value float64 `json:"value"`
	Note  string  `json:"note,omitempty"`
	State string  `json:"state,omitempty" enum:"running,done,failed"`
	Stop  *Action `json:"stop,omitempty"`
}
