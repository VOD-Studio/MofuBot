import { useState } from "react";
import type { Persona } from "#admin/entities/persona/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { report } from "#admin/shared/ui/feedback.tsx";
import type { Rehearsal } from "./types.ts";

type Entry = { self: false; text: string } | ({ self: true } & Rehearsal);

/** 试着聊几句。内容不保存，也不会发到网站上。target 决定和谁聊：一个人设，或者一个聊天室 */
export function useRehearsal(target: { site: string } & ({ persona: Persona } | { room: string })) {
	const [entries, setEntries] = useState<Entry[]>([]);
	const [busy, setBusy] = useState(false);
	/** 没有得到回复时返回 false，这句话不留在记录里 */
	const send = async (text: string) => {
		const next: Entry[] = [...entries, { self: false, text }];
		setEntries(next);
		setBusy(true);
		try {
			const messages = next
				.filter((v) => !(v.self && v.silent))
				.map((v) => ({
					self: v.self,
					text: v.self ? [...v.texts, v.voice_text].filter(Boolean).join("\n") || "（发了一张图）" : v.text,
				}))
				.slice(-40);
			const reply = await api<Rehearsal>("POST", "rehearsals", { ...target, messages });
			setEntries([...next, { self: true, ...reply }]);
			return true;
		} catch (error) {
			setEntries(entries);
			report(error);
			return false;
		} finally {
			setBusy(false);
		}
	};
	return { entries, busy, send, clear: () => setEntries([]) };
}
