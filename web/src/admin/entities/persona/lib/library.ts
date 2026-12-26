import type { Persona, PersonaLibrary } from "../model/types.ts";

/** 全部机器人，自己的在前 */
export const everyone = (library: PersonaLibrary): Persona[] => [...library.personas, library.default, ...library.presets];
export const isOwn = (library: PersonaLibrary, id: string) => library.personas.some((p) => p.id === id);
/** 按编号查找，已经删除的按默认的算 */
export const personaOf = (library: PersonaLibrary, id = "") => everyone(library).find((p) => p.id === id) ?? library.default;
/** 正在某处接待的，按出现的先后 */
export const working = (library: PersonaLibrary) => {
	const ids = [...Object.values(library.on_duty), ...Object.values(library.on_platforms)].map((v) => v.persona);
	return [...new Set(ids)].map((id) => personaOf(library, id));
};
/** 它现在的心情，没有特别的心情时为空 */
export const moodOf = (library: PersonaLibrary, id: string) =>
	[...Object.values(library.on_duty), ...Object.values(library.on_platforms)].find((v) => v.persona === id && v.mood.text)?.mood
		.text ?? "";
