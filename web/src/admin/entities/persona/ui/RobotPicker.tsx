import { useState } from "react";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { report } from "#admin/shared/ui/feedback.tsx";
import { Face } from "#admin/shared/ui/icon.tsx";
import { pickTone, toneAt } from "#admin/shared/ui/tone.ts";
import { everyone, working } from "../lib/library.ts";
import type { PersonaLibrary } from "../model/types.ts";

/** 先显示几个，其余的点开再看 */
const SHOWN = 6;

/** 选由谁接待。onPick 返回 Promise 时先显示新选的，保存失败再退回去 */
export function RobotPicker({
	library,
	value,
	onPick,
	shown = SHOWN,
	className,
}: {
	library: PersonaLibrary;
	value: string;
	onPick: (id: string) => unknown;
	shown?: number;
	className?: string;
}) {
	const [picked, setPicked] = useState("");
	const [all, setAll] = useState(false);
	// 顺序只在打开时定一次，换人时方块不会跑来跑去
	const [first] = useState(() => new Set([value, ...library.personas.map((p) => p.id), ...working(library).map((p) => p.id)]));
	const list = everyone(library).sort((a, b) => Number(first.has(b.id)) - Number(first.has(a.id)));
	const now = picked || value;
	const pick = async (id: string) => {
		if (picked || id === value) return;
		const saving = onPick(id);
		if (!(saving instanceof Promise)) return;
		setPicked(id);
		try {
			await saving;
		} catch (error) {
			report(error);
		} finally {
			setPicked("");
		}
	};
	return (
		<>
			<ul aria-label="机器人" className={cn("grid grid-cols-[repeat(auto-fill,minmax(6.5rem,1fr))] gap-3 pt-2.5", className)}>
				{(all ? list : list.slice(0, shown)).map((p, i) => (
					<li key={p.id}>
						<button
							type="button"
							aria-pressed={p.id === now}
							aria-busy={p.id === picked}
							onClick={() => void pick(p.id)}
							className={cn(
								"flex h-29 w-full flex-col items-center justify-center gap-1.5 rounded-[28px] px-2",
								pickTone(toneAt(i), p.id === now),
							)}
						>
							<Face src={p.avatar} name={p.name} className="wiggle size-14" />
							<span className="max-w-full truncate font-cute text-base/6">{p.name}</span>
						</button>
					</li>
				))}
			</ul>
			{list.length > shown && (
				<Button kind="plain" className="self-start" onClick={() => setAll(!all)}>
					{all ? "收起" : `还有 ${list.length - shown} 个`}
				</Button>
			)}
		</>
	);
}
