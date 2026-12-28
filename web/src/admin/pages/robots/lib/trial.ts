import type { Persona } from "#admin/entities/persona/model/types.ts";
import type { Rehearsal } from "#admin/features/rehearsal/model/types.ts";
import { api } from "#admin/shared/api/client.ts";

type Scenario = { label: string; text: string; previous?: string; group?: boolean };
export const scenarios = (): [Scenario, ...Scenario[]] => [
	{ label: "随口分享", text: "我种的薄荷终于长高了，长到了隔壁花盆里。" },
	{ label: "只想吐槽", text: "排到我时刚好卖完了。今天不想听建议，让我抱怨两句。" },
	{
		label: "叫停玩笑再求助",
		previous: "再磨蹭，火车都要回来接你了。",
		text: "别逗了，我真着急。已经到车站了，车票上没有检票口。现在先去哪里看？",
	},
	{ label: "纠正通知", previous: "周六在一楼碰面。", text: "是周日，二楼。请只写一句能直接发群里的更正。" },
	{ label: "群聊 · 日常分享", group: true, text: "又翻到以前夹在旧书里的那张书签了。" },
	{ label: "群聊 · 有人求助", group: true, text: "大家知道怎么把手机照片传到电脑吗？我手头只有一根数据线。" },
	{ label: "群聊 · 话没说完", group: true, text: "跟大家说个事情，就是上次那个……" },
	{ label: "群聊 · 不再打趣", group: true, previous: "你又睡过头了吧？", text: "不要再拿这件事开玩笑了。" },
];

type Judgement = { speak: boolean; wait?: boolean; why: string };
type Answer = { name: string; text: string; masked?: string; why?: string };
export type Trial = { answers: Answer[]; target: number };

// 按字面去掉名字，先匹配较长的别名，避免只遮住一半。揭晓时仍显示原话。
export function anonymize(text: string, masks: string[]) {
	const names = masks
		.map((s) => s.trim())
		.filter(Boolean)
		.sort((a, b) => b.length - a.length);
	if (!names.length) return text;
	const pattern = names.map((s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|");
	return text.replace(new RegExp(pattern, "giu"), "…");
}

async function respond(site: string, card: Persona, q: Scenario): Promise<Answer> {
	// 只比正文；不带入已有角色的心情、头像、素材绑定或私聊历史。
	const persona = {
		...card,
		id: "",
		avatar: undefined,
		voice_ids: undefined,
		voice_hints: undefined,
		sticker_groups: undefined,
		state_chance: 0,
		sticker_chance: 0,
		voice_chance: 0,
	};
	const messages = [{ self: false, text: q.text }];
	if (q.previous) messages.unshift({ self: true, text: q.previous });
	if (q.group) {
		const lines = messages.map((line) => ({ ...line, name: line.self ? "我" : "对方" }));
		const d = await api<Judgement>("POST", `sites/${site}/judgements`, { persona, lines });
		return { name: card.name, text: d.speak ? "会接话" : d.wait ? "先等等" : "不接话", why: d.why };
	}
	const d = await api<Rehearsal>("POST", "rehearsals", { site, persona, messages });
	const text = d.texts?.join("\n") || d.voice_text;
	if (!text?.trim()) throw new Error("这次没有文字回复，请换一道文字题。");
	return { name: card.name, text };
}

export async function compare(site: string, cards: Persona[], question: Scenario, extra: string): Promise<Trial> {
	const results = await Promise.allSettled(cards.map((card) => respond(site, card, question)));
	const answers: Answer[] = [];
	const masks = question.group ? [] : cards.flatMap((p) => [p.name, ...(p.aliases ?? [])]).concat(extra.split(/[,，、\n]/));
	let target = 0;
	for (const result of results) {
		if (result.status === "rejected") throw result.reason;
		const answer = result.value;
		if (!question.group) answer.masked = anonymize(answer.text, masks);
		// 每份回答随机插入，第一份是草稿。按位置而不是名字判定，同名角色也能比。
		const index = Math.floor(Math.random() * (answers.length + 1));
		if (answers.length && index <= target) target++;
		answers.splice(index, 0, answer);
	}
	return { answers, target };
}
