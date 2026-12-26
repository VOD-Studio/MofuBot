import { accountOf } from "#admin/entities/platform/lib/platform.ts";
import type { Platforms } from "#admin/entities/platform/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { change } from "#admin/shared/api/query.ts";
import { toast } from "#admin/shared/ui/feedback.tsx";
import type { Place } from "../model/usePlaces.ts";

/** 换一个机器人在这里接待。平台账号的其他设置保持服务端现在的样子 */
export async function assign({ id, site, platform }: Pick<Place, "id" | "site" | "platform">, persona: string) {
	if (!platform) await change("PUT", `sites/${site.id}/persona`, { persona_id: persona });
	else {
		const { platforms } = await api<Platforms>("GET", "platforms");
		const now = platforms.find((p) => p.id === id) ?? platform;
		await change("PUT", `sites/${site.id}/platforms`, { ...accountOf(now), persona_id: persona });
	}
	toast("换好了，下一句话就由它来说");
}
