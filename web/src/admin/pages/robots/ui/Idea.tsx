import { useState } from "react";
import type { Persona } from "#admin/entities/persona/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Area } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { personaDraftPatch } from "../lib/card.ts";

/** 用一句话写一个机器人，给出 base 时改写它 */
export function Idea({
	base,
	label,
	onWritten,
}: {
	base?: Persona;
	label: string;
	onWritten: (next: Partial<Persona>) => unknown;
}) {
	const [idea, setIdea] = useState("");
	return (
		<Card tone="lemon" className="gap-3! p-4!">
			<Area
				rows={2}
				aria-label="一句话说说想要什么样的"
				placeholder={base ? "想改成什么样，比如：再毒舌一点，不要用感叹号" : "比如：爱吐槽的图书管理员。也可以粘贴现成的提示词"}
				value={idea}
				onChange={setIdea}
			/>
			<Button
				kind="primary"
				className="self-end"
				disabled={!idea.trim()}
				onClick={async () => {
					const next = await api<Persona>("POST", "persona-drafts", { idea, base });
					await onWritten(personaDraftPatch(next));
					toast("写好了，看看满不满意，满意就保存");
				}}
			>
				{label}
			</Button>
		</Card>
	);
}
