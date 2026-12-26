/** 每个栏目一打开就要的数据，都属于选中的网站 */
const NEEDS = {
	rooms: ["rooms", "settings"],
	traces: ["traces", "settings"],
	calls: ["calls"],
};
export type TabId = keyof typeof NEEDS;
export const tabOf = (id = ""): TabId => (Object.hasOwn(NEEDS, id) ? (id as TabId) : "rooms");
export const tabNeeds = (site: string, tab?: string) => NEEDS[tabOf(tab)].map((name) => `sites/${site}/${name}`);
