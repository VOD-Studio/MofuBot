/** 首页的一幕。每幕一个文件，写在 src/scenes，按文件名排序；底部的时间条和切换都由这里生成。 */
export interface Scene {
	time: string;
	/** 时间条上的名字 */
	name: string;
	title: string;
	text: string;
	href: string;
	more: string;
	/** src/img 里的插图，角色在文字的另一侧 */
	image: string;
	/** 第一幕从窗户里看进去，要说明画的是什么 */
	alt?: string;
	/** 文字在哪一侧 */
	side: "left" | "right";
	/** 画面是深是浅，决定文字和顶栏的颜色 */
	tone: "light" | "dark";
	/** 插图边缘的颜色，手机上图和文字之间用它过渡 */
	background: string;
	/** 演示的内容比较高，标题和正文让出地方 */
	tight?: boolean;
	/** 演示的是写好的对话时必须标明 */
	scripted?: boolean;
}
type Module = { default: () => unknown; scene: Scene };

export const scenes = Object.values(import.meta.glob<Module>("../scenes/*.astro", { eager: true })).map(
	({ default: Demo, scene }) => ({ Demo, ...scene }),
);
