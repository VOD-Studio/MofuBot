import { personaOf } from "#admin/entities/persona/lib/library.ts";
import type { Persona, PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { iconOf, pollPlatforms, stateOf } from "#admin/entities/platform/lib/platform.ts";
import type { Platform, PlatformKind, Platforms } from "#admin/entities/platform/model/types.ts";
import { type Site, siteName } from "#admin/entities/site/model/types.ts";
import { useData } from "#admin/shared/api/query.ts";
import type { IconName } from "#admin/shared/ui/icon.tsx";
import type { Tone } from "#admin/shared/ui/tone.ts";

/** 机器人待着的一个地方：网站，或者聊天平台上的一个账号 */
export interface Place {
	id: string;
	name: string;
	/** 哪一类地方，例如“网站”“QQ” */
	type: string;
	icon: IconName;
	/** 记忆和内容归在哪个网站 */
	site: Site;
	/** 是网站自己时没有 */
	platform?: Platform;
	kind?: PlatformKind;
	robot: Persona;
	state: { label: string; tone: Tone };
}
/** 地方用到的数据，打开页面之前先读 */
export const PLACES = ["sites", "platforms", "personas"];

const siteState = (site: Site): Place["state"] =>
	!site.enabled
		? { label: "已停用", tone: "off" }
		: site.online
			? { label: "已连接", tone: "mint" }
			: site.hello.name
				? { label: "断开了", tone: "pink" }
				: { label: "等它连过来", tone: "lilac" };

export function usePlaces(options?: { live?: boolean }) {
	const live = options?.live ?? false;
	const { sites } = useData<{ sites: Site[] }>("sites", live ? () => 30_000 : undefined);
	const { kinds, platforms } = useData<Platforms>("platforms", live ? pollPlatforms : undefined);
	const library = useData<PersonaLibrary>("personas");
	const places: Place[] = sites.map((site) => ({
		id: site.id,
		name: siteName(site),
		type: "网站",
		icon: "site",
		site,
		robot: personaOf(library, library.on_duty[site.id]?.persona),
		state: siteState(site),
	}));
	for (const p of platforms) {
		const site = sites.find((s) => s.id === p.site_id);
		const kind = kinds.find((k) => k.id === p.kind);
		if (!site || !kind) continue;
		places.push({
			id: p.id,
			name: p.name,
			type: kind.label,
			icon: iconOf(p.kind),
			site,
			platform: p,
			kind,
			robot: personaOf(library, library.on_platforms[p.id]?.persona),
			state: stateOf(p, kind),
		});
	}
	return { places, sites, kinds, library };
}
