import { readFileSync } from "node:fs";

/** 站内地址，自动带上部署的子路径。 */
export const url = (path = "") => import.meta.env.BASE_URL.replace(/\/?$/, "/") + path;

/** 主导航 */
export const NAV = [
	["features", "功能"],
	["plugins", "插件"],
	["docs/", "文档"],
	["changelog", "更新日志"],
	["about", "关于"],
] as const;

/** 读取仓库里的文件，路径从仓库根目录算起。构建时的工作目录固定是 site。 */
export const read = (path: string) => readFileSync(`${process.cwd()}/../${path}`, "utf8");

const found = /^## (\d+\.\d+\.\d+)/m.exec(read("site/.astro/changelog.md"))?.[1];
if (!found) throw new Error("没有读到更新日志中的版本号");
export const version = found;
