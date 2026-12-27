import { said } from "#admin/entities/plugin/lib/text.ts";
import type { Release } from "#admin/entities/plugin/model/types.ts";
import type { Language } from "#admin/shared/i18n/i18n.ts";
import { dated } from "#common/format.ts";

/** 这一版改了什么 */
export const notesOf = (r: Release, language: Language) => said(language, r.notes, r.notes_locales);

/** 版本号后面的一句：日期、是不是最新、能不能装 */
export const aboutRelease = (r: Release, latest?: string) =>
	[r.date && dated(r.date), r.version === latest && "最新", r.beta && "测试版", r.blocked && `要 MofuBot ${r.min_mofubot} 以上`]
		.filter(Boolean)
		.join("，");

/** 按版本号或改动查找，再按大版本分组 */
export function grouped(versions: Release[], query: string, language: Language) {
	const words = query.toLowerCase().split(/\s+/).filter(Boolean);
	const found = versions.filter((r) => {
		const text = `${r.version} ${r.notes ?? ""} ${notesOf(r, language)}`.toLowerCase();
		return words.every((word) => text.includes(word));
	});
	return [...Map.groupBy(found, (r) => `${r.version.replace(/^v/, "").split(".")[0]}.x`)];
}
