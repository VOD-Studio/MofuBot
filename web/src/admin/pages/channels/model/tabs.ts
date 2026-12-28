/** 每个栏目一打开就要的数据，SHARED 之外的都属于这个网站 */
const NEEDS = {
	settings: ["settings", "personas", "prompts", "plugins", "places"],
	look: ["settings", "personas"],
	functions: ["functions", "settings"],
	grants: ["grants", "functions", "settings", "personas"],
	content: ["documents"],
	diagnostics: ["diagnostics"],
};
const SHARED = new Set(["personas", "prompts", "plugins"]);

export type TabId = keyof typeof NEEDS;
/** 地址里的栏目，不认识的当作设置 */
export const tabOf = (id = ""): TabId => (Object.hasOwn(NEEDS, id) ? (id as TabId) : "settings");
/** 栏目需要的数据，指向栏目名称时就开始读取 */
export const tabNeeds = (site: string, tab?: string) =>
	NEEDS[tabOf(tab)].map((name) => {
		if (name === "places") return placeNeeds(site);
		return SHARED.has(name) ? name : `sites/${site}/${name}`;
	});
/** 渠道里关掉了哪些插件 */
export const placeNeeds = (place: string) => `places/${place}/plugins`;
