import type { Persona } from "#admin/entities/persona/model/types.ts";
import { cardFromPng, cardPreferences, personaCardJSON, personaFromCard } from "./card.ts";

const AVATAR_LIMIT = 500 << 10;

export function readImage(file: Blob): Promise<string> {
	return new Promise((resolve, reject) => {
		if (file.size > AVATAR_LIMIT) return reject(new Error(`图片不能超过 ${AVATAR_LIMIT >> 10} KB`));
		const reader = new FileReader();
		reader.onload = () => resolve(String(reader.result));
		reader.onerror = () => reject(reader.error);
		reader.readAsDataURL(file);
	});
}

/** 从角色卡文件读出人设。PNG 角色卡的图片同时用作头像，太大时留空 */
export async function readCard(file: File, base: Persona): Promise<Persona> {
	const bytes = new Uint8Array(await file.arrayBuffer());
	const png = bytes[0] === 0x89;
	const persona = personaFromCard((png ? cardFromPng(bytes) : new TextDecoder().decode(bytes)) ?? "", base);
	return png ? { ...persona, avatar: await readImage(new Blob([bytes], { type: "image/png" })).catch(() => "") } : persona;
}

export function exportPersona(persona: Persona) {
	const link = document.createElement("a");
	link.href = URL.createObjectURL(new Blob([personaCardJSON(persona)], { type: "application/json" }));
	link.download = `${persona.name}.json`;
	link.click();
	setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
}

/** 除了音色都一样 */
export const sameCard = (a: Persona, b: Persona) =>
	JSON.stringify({ ...a, ...cardPreferences(a), voice_ids: undefined }) ===
	JSON.stringify({ ...b, ...cardPreferences(b), voice_ids: undefined });
