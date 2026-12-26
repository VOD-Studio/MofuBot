/** 每个栏目一打开就要的数据，不含跟着网站变的 */
const NEEDS = {
	profile: ["platforms"],
	voice: ["models", "songs", "covers", "voices"],
	stickers: ["stickers"],
	memory: ["platforms"],
	diary: [],
};
export type TabId = keyof typeof NEEDS;
export const tabOf = (id = ""): TabId => (Object.hasOwn(NEEDS, id) ? (id as TabId) : "profile");
export const tabNeeds = (tab?: string): string[] => NEEDS[tabOf(tab)];
/** 还没有保存过的机器人，用在地址里 */
export const NEW = "new";
