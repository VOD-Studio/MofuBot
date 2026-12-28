import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { Showing } from "#common/theme.ts";

const HEIGHT = 700;
/** 窄于 480 时窗口铺满屏幕，和手机上一样 */
const WIDTH = { desktop: 520, phone: 390 };

/**
 * 真正的聊天窗口，在单独的框里运行：站长写的 CSS 碰不到后台，手机上的样子也能照实显示。
 * 放不下时整个缩小，里面的宽度不变。
 */
export function Stage({ device, ...showing }: Showing & { device: keyof typeof WIDTH }) {
	const box = useRef<HTMLDivElement>(null);
	const frame = useRef<HTMLIFrameElement>(null);
	const [ready, setReady] = useState(false);
	const [room, setRoom] = useState(0);
	useLayoutEffect(() => {
		const el = box.current;
		if (!el) return;
		const observer = new ResizeObserver(() => setRoom(el.clientWidth));
		observer.observe(el);
		return () => observer.disconnect();
	}, []);
	useEffect(() => {
		const hear = ({ source, data }: MessageEvent) => {
			if (source === frame.current?.contentWindow && data === "mofubot:preview") setReady(true);
		};
		addEventListener("message", hear);
		return () => removeEventListener("message", hear);
	}, []);
	const sent = JSON.stringify(showing);
	useEffect(() => {
		// 框里是同一个来源的空白页，没有别人能收到
		if (ready) frame.current?.contentWindow?.postMessage(JSON.parse(sent), "*");
	}, [ready, sent]);
	const width = WIDTH[device];
	const scale = Math.min(1, room / width);
	return (
		<div ref={box} className="overflow-hidden" style={{ height: HEIGHT * scale }}>
			<iframe
				ref={frame}
				title="聊天窗口的预览"
				srcDoc={`<!doctype html><meta charset="utf-8"><body><script src="${new URL("./preview.js", location.href).pathname}"></script>`}
				className="rounded-[26px] bg-paper transition-opacity duration-300 data-[ready=false]:opacity-0"
				data-ready={ready}
				style={{
					width,
					height: HEIGHT,
					transformOrigin: "0 0",
					transform: `translateX(${Math.max(0, (room - width * scale) / 2)}px) scale(${scale})`,
				}}
			/>
		</div>
	);
}
