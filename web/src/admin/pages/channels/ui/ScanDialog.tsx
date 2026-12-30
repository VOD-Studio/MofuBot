import { useEffect, useEffectEvent, useState } from "react";
import { encode } from "uqr";
import type { Platform, Scan } from "#admin/entities/platform/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { refresh } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { report } from "#admin/shared/ui/feedback.tsx";
import { Text } from "#admin/shared/ui/field.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";

/** 二维码。四周留白不随深色模式变化，否则手机认不出来 */
function QR({ text }: { text: string }) {
	const { data, size } = encode(text, { border: 2 });
	const path = data.flatMap((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : ""))).join("");
	return (
		<svg
			viewBox={`0 0 ${size} ${size}`}
			role="img"
			aria-label="二维码"
			className="size-full bg-white"
			shapeRendering="crispEdges"
		>
			<path d={path} fill="#2b2140" />
		</svg>
	);
}

const TIPS: Record<Scan["state"] | "loading", string> = {
	loading: "正在取二维码",
	waiting: "用微信扫一扫，在手机上确认",
	scanned: "扫到了，在手机上点确认",
	code: "填上手机里显示的数字",
	done: "接上了",
	expired: "二维码过期了",
};

export function ScanDialog({
	base,
	platform,
	onClose,
	onDone,
}: {
	base: string;
	platform?: Platform;
	onClose: () => void;
	/** 接上之后做什么，省略时只更新页面上的内容 */
	onDone?: (made: Platform) => Promise<unknown>;
}) {
	const [scan, setScan] = useState<Scan | null>(null);
	const [round, setRound] = useState(0);
	const [code, setCode] = useState("");
	const state = scan?.state ?? "loading";
	const advance = ({ state, platform: made }: Scan) => {
		setScan((now) => now && { ...now, state });
		if (state === "done") (made && onDone ? onDone(made) : refresh("platforms", "sites", "personas")).catch(report);
	};
	const onPolled = useEffectEvent(advance);
	useEffect(() => {
		let live = true;
		setScan(null);
		setCode("");
		api<Scan>("POST", `${base}/scans`, { platform: platform?.id ?? "" }).then(
			(v) => live && setScan(v),
			(error) => {
				if (!live) return;
				report(error);
				setScan({ id: "", state: "expired" });
			},
		);
		return () => {
			live = false;
		};
	}, [base, platform?.id, round]);
	const id = scan?.id;
	// 需要数字时先停下来，等填好再问
	const asking = Boolean(id) && (state === "waiting" || state === "scanned");
	useEffect(() => {
		if (!asking) return;
		let live = true;
		const ask = async () => {
			while (live) {
				const next = await api<Scan>("POST", `${base}/scans/${id}`, { code: "" });
				if (!live) return;
				onPolled(next);
				await new Promise((resolve) => setTimeout(resolve, 1000));
			}
		};
		ask().catch((error) => {
			if (!live) return;
			report(error);
			setScan((now) => now && { ...now, state: "expired" });
		});
		return () => {
			live = false;
		};
	}, [asking, base, id]);
	return (
		<Dialog
			title="接到微信"
			onClose={onClose}
			actions={state === "expired" && <Button onClick={() => setRound(round + 1)}>再来一张</Button>}
		>
			<div className="flex flex-col items-center gap-4">
				<div className="relative size-60 overflow-hidden rounded-[28px] bg-white p-2.5">
					{scan?.image && <QR text={scan.image} />}
					<div
						className={cn(
							"absolute inset-0 grid place-items-center bg-white/90 transition-opacity duration-300",
							(state === "waiting" || state === "code") && "opacity-0",
						)}
					>
						{state === "loading" ? (
							<span className="acting" data-state="busy">
								<span className="spinner text-plum" aria-hidden="true" />
							</span>
						) : (
							<Icon name={state === "expired" ? "refresh" : state === "done" ? "check" : "bubbles"} size={84} />
						)}
					</div>
				</div>
				<p role="status" className="font-cute text-lg">
					{TIPS[state]}
				</p>
				<div className="h-12 w-60">
					{state === "code" && (
						<div className="flex gap-2">
							<Text aria-label="手机上的数字" inputMode="numeric" value={code} onChange={setCode} />
							<Button
								kind="primary"
								className="shrink-0"
								onClick={async () => advance(await api<Scan>("POST", `${base}/scans/${id}`, { code: code.trim() }))}
							>
								确定
							</Button>
						</div>
					)}
				</div>
				<Hint>只能私聊。对方先跟它说过话，它才能回。</Hint>
			</div>
		</Dialog>
	);
}
