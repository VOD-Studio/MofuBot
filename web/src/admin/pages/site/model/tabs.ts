/** 每个栏目一打开就要的数据，SHARED 之外的都属于这个网站 */
export const NEEDS = {
	settings: ["settings", "personas", "prompts"],
	chat: ["rooms", "settings"],
	platforms: ["platforms"],
	journal: ["settings", "journal"],
	functions: ["functions", "settings"],
	content: ["documents"],
	calls: ["calls"],
	traces: ["settings", "traces"],
};
const SHARED = new Set(["personas", "prompts"]);

export type TabId = keyof typeof NEEDS;
/** 地址里的栏目，不认识的当作设置 */
export const tabOf = (id = ""): TabId => (Object.hasOwn(NEEDS, id) ? (id as TabId) : "settings");
/** 栏目需要的数据，指向栏目名称时就开始读取 */
export const tabNeeds = (site: string, tab?: string) =>
	NEEDS[tabOf(tab)].map((name) => (SHARED.has(name) ? name : `sites/${site}/${name}`));
