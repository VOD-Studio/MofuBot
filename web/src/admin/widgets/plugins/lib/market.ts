export const official = "https://vod-studio.github.io/MofuBot-Plugins/index.json";

/** 安装别人写的插件之前的提醒 */
export const trust = () => "插件会作为程序在服务器上运行，能读取 MofuBot 的数据。只安装你信任的插件。继续？";

/** 插件从哪里来，不知道时为空 */
export function origin(source: string) {
	if (source === "bundled") return "自带";
	if (source === official) return "官方扩展";
	if (source === "upload") return "自己上传";
	return source && new URL(source).host;
}
