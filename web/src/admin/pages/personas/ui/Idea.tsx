import { useState } from "react";
import type { Persona } from "#admin/entities/persona/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Area } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";

/** 用一句话写一个新人设，或者改写现在这个 */
export function Idea({
	current,
	onWritten,
}: {
	current: Persona;
	onWritten: (next: Partial<Persona>, fresh: boolean) => unknown;
}) {
	const [idea, setIdea] = useState("");
	const write = async (base?: Persona) => {
		// 编号和头像不归它写
		const { id: _, avatar: __, ...next } = await api<Persona>("POST", "persona-drafts", { idea, base });
		await onWritten(next, !base);
		setIdea("");
		toast("写好了，看看满不满意，满意就保存");
	};
	return (
		<Card tone="lemon" tape className="gap-3! p-4!">
			<Area
				rows={1}
				aria-label="一句话说说想要什么样的"
				placeholder="一句话说说想要什么样的，比如：爱吐槽的图书管理员。也可以粘贴现成的提示词"
				value={idea}
				onChange={setIdea}
			/>
			<div className="flex flex-wrap justify-end gap-2.5">
				{current.identity.trim() && (
					<Button disabled={!idea.trim()} onClick={() => write(current)}>
						改现在这个
					</Button>
				)}
				<Button kind="primary" disabled={!idea.trim()} onClick={() => write()}>
					写个新的
				</Button>
			</div>
		</Card>
	);
}
