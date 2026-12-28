import type { Persona } from "#admin/entities/persona/model/types.ts";

export const PERSONA_DETAIL_LIMIT = 500;

/** 与服务端一样按 Unicode 码点计数，而不是 UTF-16 单元。 */
export function personaDetailLength(text = ""): number {
	let length = 0;
	for (const _ of text) length++;
	return length;
}

export const personaDetailsTooLong = ({ humor, familiarity }: Pick<Persona, "humor" | "familiarity">) =>
	personaDetailLength(humor) > PERSONA_DETAIL_LIMIT || personaDetailLength(familiarity) > PERSONA_DETAIL_LIMIT;

/** 读取 PNG 里以 tEXt 块保存的角色卡，新版放在 ccv3，旧版放在 chara */
export function cardFromPng(bytes: Uint8Array): string | undefined {
	const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
	const latin = new TextDecoder("latin1");
	const found: Record<string, string> = {};
	for (let at = 8; at + 12 <= bytes.length; ) {
		const size = view.getUint32(at);
		const type = latin.decode(bytes.subarray(at + 4, at + 8));
		const data = bytes.subarray(at + 8, at + 8 + size);
		const split = data.indexOf(0);
		if (type === "tEXt" && split > 0) found[latin.decode(data.subarray(0, split))] = latin.decode(data.subarray(split + 1));
		if (type === "IEND") break;
		at += size + 12;
	}
	const encoded = found.ccv3 ?? found.chara;
	if (!encoded) return undefined;
	return new TextDecoder().decode(Uint8Array.from(atob(encoded), (c) => c.charCodeAt(0)));
}

function clip(text: string, limit: number): string {
	let end = 0;
	for (const char of text) {
		if (limit-- === 0) return text.slice(0, end);
		end += char.length;
	}
	return text;
}

type CardPreferences = Pick<Persona, "perspective" | "humor" | "familiarity" | "participation">;

/** 空白项不进入卡片；保留有内容的原文和认识的参与档位。 */
export function cardPreferences({
	perspective,
	humor,
	familiarity,
	participation,
}: { [K in keyof CardPreferences]?: unknown }): CardPreferences {
	const text = (value: unknown) => (typeof value === "string" && value.trim() !== "" ? value : undefined);
	let preferences: Persona["participation"];
	if (participation && typeof participation === "object" && !Array.isArray(participation)) {
		const fields = participation as Record<string, unknown>;
		for (const key of ["eager", "selective", "listen", "avoid"] as const) {
			const value = text(fields[key]);
			if (value === undefined) continue;
			preferences ??= {};
			preferences[key] = value;
		}
	}
	return {
		perspective: text(perspective),
		humor: text(humor),
		familiarity: text(familiarity),
		participation: preferences,
	};
}

/** 接口返回的是完整草稿，省略的选填项要覆盖旧值；编号和头像不归它写。 */
export function personaDraftPatch({ id: _, avatar: __, ...next }: Persona): Partial<Persona> {
	return {
		...next,
		...cardPreferences(next),
		interests: next.interests,
		reactions: next.reactions,
		examples: next.examples,
	};
}

/** 选好的音色只对这台服务有意义，不导出 */
export function personaCardJSON({ id: _, voice_ids: __, ...persona }: Persona): string {
	return JSON.stringify({ ...persona, ...cardPreferences(persona) }, null, 2);
}

/** 支持 SillyTavern 与本机导出的角色卡。新的角色不沿用 base 的聊天偏好和示例 */
export function personaFromCard(json: string, base: Persona): Persona {
	let card: Record<string, unknown>;
	try {
		const parsed = JSON.parse(json);
		card = parsed?.data ?? parsed ?? {};
	} catch {
		throw new Error("文件里没有可以识别的角色卡");
	}
	const field = (key: string) => {
		const value = card[key];
		return typeof value === "string" ? value : undefined;
	};
	if (typeof card.identity === "string") {
		return {
			...base,
			...card,
			id: "",
			voice_ids: undefined,
			...cardPreferences(card),
			interests: field("interests"),
			reactions: field("reactions"),
			examples: field("examples"),
		};
	}
	const name = field("name")?.trim() ?? "";
	const text = (key: string) =>
		(field(key) ?? "")
			.replace(/\{\{char\}\}|<BOT>/gi, () => name)
			.replace(/\{\{user\}\}|<USER>/gi, "对方")
			.trim();
	const identity = [text("description"), text("personality"), text("scenario")].filter(Boolean).join("\n\n");
	if (!name || !identity) throw new Error("文件里没有可以识别的角色卡");
	const examples = text("mes_example")
		.replace(/<START>\s*/gi, "\n")
		.trim();
	return {
		...base,
		id: "",
		name: clip(name, 40),
		aliases: [],
		avatar: "",
		identity: clip(identity, 8000),
		style: "",
		...cardPreferences({}),
		interests: undefined,
		reactions: undefined,
		examples: examples ? clip(examples, 4000) : undefined,
		states: [],
		group: "",
		private: "",
		boundaries: "",
		greeting: text("first_mes"),
	};
}
