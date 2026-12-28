/** 每个栏目一打开就要的数据 */
const NEEDS = {
	models: ["models", "connections"],
	tools: ["connections", "sites", "files"],
	agents: ["connections", "sites"],
	guides: ["connections", "sites"],
	plugins: ["plugins", "sites"],
};
export type TabId = keyof typeof NEEDS;
export const tabOf = (id = ""): TabId => (Object.hasOwn(NEEDS, id) ? (id as TabId) : "models");
export const tabNeeds = (tab?: string) => NEEDS[tabOf(tab)];
