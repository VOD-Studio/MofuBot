// 独立前端的样例：几个人在同一块画布上画，谁画了一笔，别人马上看到。
// 在自己的项目里把下面的路径换成 @mofubot/sdk/app。
import { connect } from "../../../sdk/typescript/src/app.ts";

interface Stroke {
	tone: string;
	/** x、y 交替，是相对画布宽高的千分比，画布大小不同时位置也对得上 */
	points: number[];
}

const PENS: Record<string, { color: string; zh: string; en: string; ja: string }> = {
	pink: { color: "#ff7fa2", zh: "粉色", en: "Pink", ja: "ピンク" },
	lemon: { color: "#ffc93c", zh: "黄色", en: "Yellow", ja: "黄" },
	mint: { color: "#4fc9a0", zh: "绿色", en: "Green", ja: "緑" },
	sky: { color: "#4da8f5", zh: "蓝色", en: "Blue", ja: "青" },
	lilac: { color: "#9d82f0", zh: "紫色", en: "Purple", ja: "紫" },
};
const WORDS = {
	zh: { clear: "擦干净", title: "把整块画布擦干净？", text: "大家画的都会消失。" },
	en: { clear: "Wipe clean", title: "Wipe the whole canvas?", text: "Everyone’s drawing will be gone." },
	ja: { clear: "全部消す", title: "キャンバスを全部消しますか？", text: "みんなの絵が消えます。" },
};
const find = <T extends Element>(selector: string) => document.querySelector(selector) as T;

const host = await connect();
const canvas = find<HTMLCanvasElement>("canvas");
const pens = find<HTMLElement>(".pens");
const clear = find<HTMLButtonElement>(".clear");
const pencil = canvas.getContext("2d") as CanvasRenderingContext2D;
let strokes: Stroke[] = [];
let pen = "pink";
const language = () => {
	const lang = host.state.lang.slice(0, 2);
	return lang === "en" || lang === "ja" ? lang : "zh";
};

function draw({ tone, points }: Stroke) {
	pencil.strokeStyle = PENS[tone]?.color ?? "#ff7fa2";
	pencil.lineWidth = 6;
	pencil.lineCap = pencil.lineJoin = "round";
	pencil.beginPath();
	for (let i = 0; i < points.length; i += 2)
		pencil.lineTo(((points[i] ?? 0) / 1000) * canvas.clientWidth, ((points[i + 1] ?? 0) / 1000) * canvas.clientHeight);
	pencil.stroke();
}
function redraw() {
	canvas.width = canvas.clientWidth * devicePixelRatio;
	canvas.height = canvas.clientHeight * devicePixelRatio;
	pencil.scale(devicePixelRatio, devicePixelRatio);
	for (const one of strokes) draw(one);
}
new ResizeObserver(redraw).observe(canvas);

host.watch(() => {
	const words = WORDS[language()];
	clear.textContent = words.clear;
	pens.replaceChildren(
		...Object.entries(PENS).map(([tone, one]) => {
			const button = document.createElement("button");
			button.type = "button";
			button.style.setProperty("--pen", one.color);
			button.setAttribute("role", "radio");
			button.setAttribute("aria-label", one[language()]);
			button.setAttribute("aria-checked", String(tone === pen));
			button.onclick = () => {
				pen = tone;
				for (const other of pens.children) other.setAttribute("aria-checked", String(other === button));
			};
			return button;
		}),
	);
});

const say = (error: unknown) => host.toast(error instanceof Error ? error.message : String(error), "danger");
canvas.onpointerdown = (start) => {
	const mine: Stroke = { tone: pen, points: [] };
	const add = (e: PointerEvent) => {
		const at = (value: number, whole: number) => Math.min(1000, Math.max(0, Math.round((value / whole) * 1000)));
		if (mine.points.length < 800) mine.points.push(at(e.offsetX, canvas.clientWidth), at(e.offsetY, canvas.clientHeight));
		draw({ ...mine, points: mine.points.slice(-4) });
	};
	add(start);
	canvas.setPointerCapture(start.pointerId);
	canvas.onpointermove = add;
	canvas.onpointerup = canvas.onpointercancel = () => {
		canvas.onpointermove = canvas.onpointerup = canvas.onpointercancel = null;
		if (mine.points.length < 4) return;
		strokes.push(mine);
		host.call("draw", mine).catch(say);
	};
};
clear.onclick = async () => {
	const { title, text, clear: label } = WORDS[language()];
	if (await host.ask({ title, text, label, danger: true })) host.call("clear").catch(say);
};

// 自己画的也会推回来，盖在原来的上面看不出差别
host.on<Stroke>("stroke", (one) => {
	strokes.push(one);
	draw(one);
});
const load = async () => {
	strokes = await host.call<Stroke[]>("strokes");
	redraw();
};
host.on("clear", () => {
	strokes = [];
	redraw();
});
// 断线重连期间可能漏掉几笔
host.on("reload", () => void load().catch(say));
await load().catch(say);
