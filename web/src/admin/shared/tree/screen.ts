import { createContext, useCallback, useContext, useEffect, useRef, useState } from "react";
import { useAction } from "../ui/action.ts";
import { ask, toast } from "../ui/feedback.tsx";
import { collect, type Draft, fieldsOf, type Wrong } from "./form.ts";
import { type Host, newKey, Refused } from "./host.ts";
import { nodesOf, patch, walk } from "./patch.ts";
import { amended, follow, keyOf } from "./route.ts";
import type { Action, Reply, Route, View } from "./types.ts";

export interface ScreenOptions {
	host: Host;
	plugin: string;
	ui: string;
	lang: string;
	route: Route;
	/** 换到另一个位置，replace 时不留下返回的记录 */
	go: (route: Route, replace: boolean) => void;
	context?: Record<string, string>;
	/** 不接收推送，只靠界面自己的 refresh。同时显示很多个时用，浏览器能一直连着的请求不多 */
	quiet?: boolean;
}

/** 哪里填得不对，插件给的原因是文字 */
export type Errors = Record<string, Wrong | string>;

/** 滚到哪里了，只在这个页面打开期间记得 */
const scrolled = new Map<string, number>();

/** 选了另一个会让列表从头看起，正在看第几页就不算数了 */
const pagings = (view?: View) => [...walk(nodesOf(view))].flatMap((n) => ("page" in n && n.page ? [n.page.param] : []));

/** 一个打开的插件界面：地址、内容、没提交的表单和推送都在这里 */
export function useScreen({ host, plugin, ui, lang, route, go, context, quiet }: ScreenOptions) {
	const [shown, setShown] = useState<{ view: View; route: Route }>();
	const [failure, setFailure] = useState<Error>();
	const [busy, setBusy] = useState(true);
	const [instance, setInstance] = useState<string>();
	const [opened, setOpened] = useState<string[]>([]);
	const [drafts, setDrafts] = useState<Record<string, Draft>>({});
	const [errors, setErrors] = useState<Record<string, Errors>>({});
	/** 每点一次加一，窄屏的分栏靠它知道又往前走了 */
	const [steps, setSteps] = useState(0);
	const where = keyOf(route);
	const now = useRef({ shown, route, drafts, instance, opened });
	now.current = { ...now.current, shown, route, drafts, opened };
	const loading = useRef<{ stop: AbortController; done: Promise<boolean> } | null>(null);
	const place = `${plugin}/${ui}`;

	/** 按现在的地址重新索取。silently 时失败了就留着原来的内容 */
	const load = useCallback(
		(silently = false): Promise<boolean> => {
			loading.current?.stop.abort();
			const stop = new AbortController();
			const current = () => loading.current?.stop === stop;
			const to = now.current.route;
			const run = async () => {
				try {
					const out = await host.open(plugin, ui, { instance: now.current.instance, lang, route: to, context }, stop.signal);
					if (!current()) return false;
					if (!out.view) throw new Error("这个界面要用独立前端打开");
					now.current.instance = out.instance;
					setInstance(out.instance);
					setShown({ view: out.view, route: to });
					setFailure(undefined);
					return true;
				} catch (error) {
					// 地址又变了，后面还有一次
					if (current() && !stop.signal.aborted && !(error instanceof Refused && error.code === "replaced") && !silently)
						setFailure(error instanceof Error ? error : new Error(String(error)));
					return false;
				} finally {
					if (current()) setBusy(false);
				}
			};
			if (!silently) setBusy(true);
			loading.current = { stop, done: Promise.resolve(false) };
			loading.current.done = run();
			return loading.current.done;
		},
		// context 每次都是新的对象，内容不变就不重新打开
		[host, plugin, ui, lang, JSON.stringify(context)],
	);

	useEffect(() => void load(), [load, where]);
	useEffect(
		() => () => {
			loading.current?.stop.abort();
			loading.current = null;
			if (now.current.instance) host.close(now.current.instance);
			now.current.instance = undefined;
		},
		[host, plugin, ui],
	);

	useEffect(() => {
		if (!instance || quiet) return;
		let stop = new AbortController();
		let gone = false;
		const listen = async () => {
			for (let wait = 1000; !stop.signal.aborted; wait = Math.min(wait * 2, 30_000)) {
				const { signal } = stop;
				try {
					await host.watch(instance, signal, (push) => {
						wait = 1000;
						if (push.closed) {
							gone = true;
							setFailure(new Error("插件已停用，或者正在更新"));
						}
						if (push.reload) void load(true);
						if (push.ops) setShown((v) => v && { ...v, view: patch(v.view, push.ops) });
					});
				} catch (error) {
					// 已经收起来了，下次点击时会重新打开
					if (error instanceof Refused) return;
				}
				if (signal.aborted || gone) return;
				await new Promise((done) => setTimeout(done, wait));
				// 断开的时候可能错过了更新
				if (!signal.aborted) void load(true);
			}
		};
		void listen();
		// 看不见的标签页不占着连接，回来时重新读一次
		const visibility = () => {
			if (gone) return;
			if (document.hidden) stop.abort();
			else if (stop.signal.aborted) {
				stop = new AbortController();
				void load(true);
				void listen();
			}
		};
		document.addEventListener("visibilitychange", visibility);
		return () => {
			document.removeEventListener("visibilitychange", visibility);
			stop.abort();
		};
	}, [host, instance, load, quiet]);

	const every = shown?.view.refresh ?? 0;
	useEffect(() => {
		if (!every) return;
		const timer = setInterval(() => document.hidden || void load(true), Math.max(every, 5) * 1000);
		return () => clearInterval(timer);
	}, [every, load]);

	const move = (to: Route, replace = false) => {
		// 往前走到的从头看，返回时才回到原来的位置
		if (to.path !== now.current.route.path) {
			scrolled.delete(`${place}${to.path}`);
			setOpened([]);
		}
		if (keyOf(to) !== keyOf(now.current.route)) go(to, replace);
	};
	const slot = (form: string) => `${keyOf(now.current.shown?.route ?? now.current.route)}#${form}`;
	const forget = (forms: string[]) => {
		const drop = new Set(forms.map(slot));
		const without = <T>(all: Record<string, T>) => Object.fromEntries(Object.entries(all).filter(([key]) => !drop.has(key)));
		setDrafts(without);
		setErrors(without);
	};
	const dismiss = (id: string) => {
		setOpened((list) => list.filter((v) => v !== id));
		const layer = [...walk(nodesOf(now.current.shown?.view))].find((n) => "id" in n && n.id === id);
		forget([...walk(layer)].flatMap((n) => (n.type === "form" ? [n.id] : [])));
	};

	const apply = (reply: Reply, form: string | undefined, from: string) => {
		if (reply.toast) toast(reply.toast.text, reply.toast.tone === "danger");
		if (reply.errors && Object.keys(reply.errors).length > 0) {
			if (form) reject(form, reply.errors);
			throw new Error("有几项要改一下");
		}
		if (form) forget([form]);
		if (reply.close) dismiss(reply.close);
		// 已经去了别处，原来那一页的更新用不上了
		if (keyOf(now.current.route) !== from) return;
		if (reply.view || reply.ops) setShown((v) => v && { ...v, view: patch(reply.view ?? v.view, reply.ops) });
		if (reply.to) move(follow(reply.to));
		else if (reply.reload) return load(true);
	};
	const reject = (form: string, wrong: Errors) => {
		const key = slot(form);
		setErrors((all) => ({ ...all, [key]: wrong }));
		requestAnimationFrame(() => document.querySelector<HTMLElement>("[data-wrong] :is(input, textarea, button)")?.focus());
	};

	const send = async (action: string, args: Record<string, unknown>, form: Draft | undefined) => {
		const key = newKey();
		const post = () => {
			const { instance: to, route: at } = now.current;
			if (!to) throw new Refused("", "not_found", 404);
			return host.act(to, { lang, route: at, context, action, args, form, key });
		};
		await loading.current?.done;
		try {
			return await post();
		} catch (error) {
			// 很久没动，服务端已经收起来了，这一次没有交给插件
			const stale = error instanceof Refused && error.code === "not_found";
			if (!stale && !(error instanceof TypeError)) throw error;
			if (stale && !(await load(true))) throw error;
			return post();
		}
	};

	/** 交给插件处理。extra 是控件自己加上的参数 */
	const run = async (action: Action, extra?: Record<string, unknown>) => {
		const { shown: at } = now.current;
		const from = keyOf(now.current.route);
		let values: Draft | undefined;
		if (action.form) {
			const result = collect(fieldsOf(nodesOf(at?.view), action.form) ?? [], now.current.drafts[slot(action.form)]);
			if (Object.keys(result.wrong).length > 0) {
				reject(action.form, result.wrong);
				throw new Error("有几项要改一下");
			}
			values = result.values;
		}
		await apply(await send(action.do ?? "", { ...action.args, ...extra }, values), action.form, from);
	};

	return {
		host,
		place,
		view: shown?.view,
		/** 正在显示的位置，内容到了才变 */
		at: shown?.route ?? route,
		/** 要去的位置，点了立刻就变 */
		route,
		busy,
		failure,
		opened,
		steps,
		run,
		async upload(file: File) {
			await loading.current?.done;
			const send = () => {
				if (!now.current.instance) throw new Refused("", "not_found", 404);
				return host.upload(now.current.instance, file);
			};
			try {
				return await send();
			} catch (error) {
				if (!(error instanceof Refused && error.code === "not_found") || !(await load(true))) throw error;
				return send();
			}
		},
		reload: load,
		move,
		dismiss,
		step: () => setSteps((n) => n + 1),
		show: (id: string) => setOpened((list) => (list.includes(id) ? list : [...list, id])),
		/** 改动地址里的参数，列表回到第一页 */
		choose: (param: string, value: string, replace = false) =>
			move(amended(now.current.route, { [param]: value }, pagings(now.current.shown?.view)), replace),
		turn: (param: string, value: string) => move(amended(now.current.route, { [param]: value })),
		draft: (form: string) => drafts[slot(form)] ?? {},
		errors: (form: string) => errors[slot(form)] ?? {},
		fill(form: string, key: string, value: unknown) {
			const id = slot(form);
			// 马上要提交时，下一次显示还没到
			now.current.drafts = { ...now.current.drafts, [id]: { ...now.current.drafts[id], [key]: value } };
			setDrafts((all) => ({ ...all, [id]: { ...all[id], [key]: value } }));
			setErrors((all) => {
				if (!all[id] || !(key in all[id])) return all;
				const { [key]: _, ...rest } = all[id];
				return { ...all, [id]: rest };
			});
		},
	};
}
export type Screen = ReturnType<typeof useScreen>;

export const ScreenContext = createContext<Screen | null>(null);
export function useTree() {
	const screen = useContext(ScreenContext);
	if (!screen) throw new Error("节点要放在 Tree 里");
	return screen;
}

/** 选中的值：先看地址，地址里没有时看插件给的 */
export const useParam = (param: string | undefined, given = "") => {
	const { route } = useTree();
	return (param && route.query?.[param]) || given;
};

/** 去外面的网站，先说明是哪里。不去时返回 false */
export async function away(href: string) {
	const { hostname } = new URL(href);
	if (!(await ask({ title: `去 ${hostname} 看看？`, text: "这是外面的网站，会在新标签页里打开。", label: "打开" }))) return false;
	window.open(href, "_blank", "noopener,noreferrer");
	return true;
}

/** 执行一个操作，state 用来显示按钮的状态 */
export function useAct() {
	const tree = useTree();
	const [state, run] = useAction();
	const act = async (action: Action, extra?: Record<string, unknown>) => {
		const { confirm } = action;
		if (confirm && !(await ask({ title: confirm.title, text: confirm.text, label: confirm.label }, confirm.danger))) return;
		tree.step();
		if (action.to) tree.move(follow(action.to));
		else if (action.set) tree.move(amended(tree.route, action.set));
		else if (action.open) tree.show(action.open);
		else if (action.href) await away(action.href);
		else if (action.do) await run(() => tree.run(action, extra));
	};
	return [state, act] as const;
}

/** 记住滚到哪里，返回到这一页时接着看 */
export const useScrolled = (part = "") => {
	const tree = useTree();
	const key = `${tree.place}${tree.at.path}${part}`;
	return {
		key,
		restore: (el: HTMLElement | null) => {
			if (el) el.scrollTop = scrolled.get(key) ?? 0;
		},
		save: (el: HTMLElement) => void scrolled.set(key, el.scrollTop),
	};
};
