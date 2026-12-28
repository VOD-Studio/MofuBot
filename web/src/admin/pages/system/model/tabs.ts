import { LOOK } from "#admin/widgets/admin-look/model/types.ts";
import { LOGS } from "#admin/widgets/logs/lib/logs.ts";
import { USAGE } from "#admin/widgets/usage/model/types.ts";

/** 每个栏目一打开就要的数据 */
const NEEDS = { usage: [USAGE], logs: [LOGS], look: [LOOK], care: ["status", "sites"] };
export type TabId = keyof typeof NEEDS;
export const tabOf = (id = ""): TabId => (Object.hasOwn(NEEDS, id) ? (id as TabId) : "usage");
export const tabNeeds = (tab?: string) => NEEDS[tabOf(tab)];
