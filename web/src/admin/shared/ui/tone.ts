import { cn } from "../lib/utils.ts";

export type Tone = "sky" | "pink" | "lemon" | "mint" | "lilac" | "peach" | "off";
export const TONES: Record<Tone, string> = {
	sky: "bg-sky",
	pink: "bg-pink",
	lemon: "bg-lemon",
	mint: "bg-mint",
	lilac: "bg-lilac",
	peach: "bg-peach",
	off: "bg-off",
};
export const DEEP: Record<Tone, string> = {
	sky: "bg-sky-deep",
	pink: "bg-pink-deep",
	lemon: "bg-lemon-deep",
	mint: "bg-mint-deep",
	lilac: "bg-lilac-deep",
	peach: "bg-peach-deep",
	off: "bg-off-deep",
};
const CYCLE: Tone[] = ["mint", "pink", "lemon", "lilac", "peach", "sky"];
/** 一排色块依次使用的颜色 */
export const toneAt = (i: number) => CYCLE[i % CYCLE.length] as Tone;
/** 可选色块的底色，选中时深一档 */
export const pickTone = (tone: Tone, on: boolean) => cn("pickable", (on ? DEEP : TONES)[tone]);
