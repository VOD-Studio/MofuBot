import { api } from "#admin/shared/api/client.ts";
import { refresh } from "#admin/shared/api/query.ts";
import type { OwnVoice } from "../model/types.ts";

/** 在还没有这个音色的账号里各做一份。一个账号失败不影响其余的，原因显示在它那一行 */
export async function spread(voice: OwnVoice) {
	let failed = 0;
	for (const copy of voice.copies.filter((c) => !c.ready)) {
		await api("POST", `voices/${voice.id}/copies/${copy.account}`).catch(() => failed++);
	}
	await refresh("voices");
	return failed;
}
