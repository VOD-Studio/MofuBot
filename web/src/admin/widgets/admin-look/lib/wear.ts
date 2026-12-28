import { plain } from "#admin/shared/lib/plain.ts";

/** 服务端提供的样式表，由页面引用。用默认样子打开时没有它 */
const saved = () => document.getElementById("look") as HTMLLinkElement | null;
let trying: HTMLStyleElement | undefined;

/** 整个后台先换成 css 的样子，不影响别人。刷新页面就回到保存过的，所以写坏了也不要紧 */
export function tryOn(css: string) {
	if (plain()) return;
	trying ??= document.head.appendChild(document.createElement("style"));
	if (trying.textContent !== css) trying.textContent = css;
	const link = saved();
	if (link) link.disabled = true;
}

/** 换回保存过的样子 */
export function takeOff() {
	const link = saved();
	if (link) link.disabled = false;
	trying?.remove();
	trying = undefined;
}

/** 保存之后重新读取，读到了再去掉试穿的那份，中间不会闪一下 */
export async function reload() {
	const link = saved();
	if (!link) return takeOff();
	const next = link.cloneNode() as HTMLLinkElement;
	next.disabled = false;
	next.href = `${link.href.split("?")[0]}?${Date.now()}`;
	await new Promise((done) => {
		next.onload = done;
		next.onerror = done;
		link.after(next);
	});
	link.remove();
	takeOff();
}
