import assert from "node:assert/strict";
import { test } from "node:test";
import type { Persona } from "#admin/entities/persona/model/types.ts";
import {
	cardFromPng,
	personaCardJSON,
	personaDetailsTooLong,
	personaDraftPatch,
	personaFromCard,
} from "#admin/pages/robots/lib/card.ts";
import { sameCard } from "#admin/pages/robots/lib/files.ts";

const base: Persona = {
	id: "default",
	name: "Mofu",
	identity: "i",
	style: "s",
	greeting: "g",
	sticker_chance: 0.3,
	perspective: "先留意谁没被听见",
	humor: "给失物起绰号，不拿失主开玩笑。",
	familiarity: "先聊眼前的事，多次聊过后才偶尔提到旧话题。",
	interests: "翻旧帖",
	participation: { eager: "分享旧文章", avoid: "评判不在场的人" },
	reactions: "看到好东西会分享",
	examples: "群友：有推荐吗？\n莫芙：有一篇旧文不错。",
};
const card = { spec: "chara_card_v2", data: { name: "小鲸", description: "{{char}}喜欢{{user}}", first_mes: "你好，{{user}}" } };

function chunk(type: string, data: Buffer) {
	const size = Buffer.alloc(4);
	size.writeUInt32BE(data.length);
	return Buffer.concat([size, Buffer.from(type), data, Buffer.alloc(4)]);
}

test("从 PNG 里读出角色卡", () => {
	const text = Buffer.from(`chara\0${Buffer.from(JSON.stringify(card)).toString("base64")}`);
	const png = Buffer.concat([
		Buffer.alloc(8),
		chunk("IHDR", Buffer.alloc(13)),
		chunk("tEXt", text),
		chunk("IEND", Buffer.alloc(0)),
	]);
	const persona = personaFromCard(cardFromPng(png) ?? "", base);
	assert.equal(persona.id, "");
	assert.equal(persona.name, "小鲸");
	assert.equal(persona.identity, "小鲸喜欢对方");
	assert.equal(persona.greeting, "你好，对方");
	assert.equal(persona.sticker_chance, 0.3);
	assert.equal(persona.perspective, undefined);
	assert.equal(persona.humor, undefined);
	assert.equal(persona.familiarity, undefined);
	assert.equal(persona.interests, undefined);
	assert.equal(persona.participation, undefined);
	assert.equal(persona.reactions, undefined);
	assert.equal(persona.examples, undefined);
});

test("SillyTavern 的示例单独导入，不混入风格或继承旧人设", () => {
	const data = {
		...card.data,
		mes_example: "<START>\n{{user}}：开饭了。\n{{char}}：饭来了？\n<START>\n<USER>：还没。\n<BOT>：那先办事。",
	};
	const persona = personaFromCard(JSON.stringify({ ...card, data }), base);
	assert.equal(persona.examples, "对方：开饭了。\n小鲸：饭来了？\n\n对方：还没。\n小鲸：那先办事。");
	assert.equal(persona.style, "");
	assert.equal(persona.interests, undefined);
	assert.equal(persona.reactions, undefined);
});

test("过长的 SillyTavern 示例按字裁剪，不截断表情字符", () => {
	const limit = `${"鱼".repeat(3999)}🐳`;
	const data = { ...card.data, mes_example: `${limit}尾` };
	assert.equal(personaFromCard(JSON.stringify(data), base).examples, limit);
});

test("导出的人设可以原样导入", () => {
	const saved = {
		...base,
		id: "abc",
		name: "小鲸",
		states: ["困"],
		voice: "软软的",
		voice_hints: [{ kind: "breeze", voice: "voc_a" }],
		perspective: "遇到涨潮先看还有谁在礁石上。",
		humor: "给潮池里的东西取外号。🐳\n  不拿怕水的人逗趣。",
		familiarity: "  只在对方愿意时聊起一起看过的潮水。  ",
		interests: "研究海藻",
		participation: { eager: "晒潮池照片", selective: "辨认海藻", listen: "说梦", avoid: "谣传海怪" },
		reactions: "受夸会不好意思",
		examples: "群友：好险。\n小鲸：你没事就好。",
	};
	const exported = JSON.parse(personaCardJSON({ ...saved, voice_ids: { m1: "voc_b" } }));
	const { id: _, ...portable } = saved;
	assert.deepEqual(exported, portable);
	// 旧版导出的卡可能仍带有另一台服务的音色编号。
	assert.deepEqual(personaFromCard(JSON.stringify({ ...exported, voice_ids: { m1: "voc_b" } }), base), {
		...saved,
		id: "",
		voice_ids: undefined,
	});
});

test("导入旧人设和显式留空的人设都不会沿用旧值", () => {
	const oldCard = { name: "小鲸", identity: "爱吃饭", style: "简短", private: "少用比喻", state_chance: 0 };
	const blanks = {
		perspective: " \n",
		humor: "",
		familiarity: "　\n",
		interests: "",
		participation: { eager: "", avoid: "　" },
		reactions: "",
		examples: "",
	};
	const variants: Partial<Persona>[] = [{}, blanks];
	for (const fields of variants) {
		const imported = personaFromCard(JSON.stringify({ ...oldCard, ...fields }), base);
		assert.equal(imported.perspective, undefined);
		assert.equal(imported.humor, undefined);
		assert.equal(imported.familiarity, undefined);
		assert.equal(imported.interests, fields.interests);
		assert.equal(imported.participation, undefined);
		assert.equal(imported.reactions, fields.reactions);
		assert.equal(imported.examples, fields.examples);
		assert.equal(imported.style, "简短");
		assert.equal(imported.private, "少用比喻");
		assert.equal(imported.state_chance, 0);
	}
});

test("导入人设偏好时只保留有效文字", () => {
	const imported = personaFromCard(
		JSON.stringify({
			name: "小鲸",
			identity: "爱吃饭",
			perspective: { first: "菜谱" },
			humor: ["谐音"],
			familiarity: true,
			interests: "收集菜谱",
			participation: { eager: ["新菜"], selective: "能补一份菜谱", listen: 0, avoid: null, unknown: "应该忽略" },
		}),
		base,
	);
	assert.equal(imported.perspective, undefined);
	assert.equal(imported.humor, undefined);
	assert.equal(imported.familiarity, undefined);
	assert.equal(imported.interests, "收集菜谱");
	assert.deepEqual(imported.participation, { selective: "能补一份菜谱" });
	for (const participation of ["新菜", ["新菜"], true, null]) {
		const bad = personaFromCard(JSON.stringify({ name: "小鲸", identity: "爱吃饭", participation }), base);
		assert.equal(bad.participation, undefined);
	}
});

test("导出未保存的改动时，省略空白档位而不改动其他偏好", () => {
	const sparse = JSON.parse(
		personaCardJSON({ ...base, perspective: "\n ", humor: "", participation: { eager: " ", avoid: "谣传海怪" } }),
	);
	assert.equal("perspective" in sparse, false);
	assert.equal("humor" in sparse, false);
	assert.equal(sparse.familiarity, base.familiarity);
	assert.deepEqual(sparse.participation, { avoid: "谣传海怪" });
	assert.equal(sparse.interests, base.interests);
	const blank = JSON.parse(personaCardJSON({ ...base, familiarity: "　", participation: { eager: "　" } }));
	assert.equal("familiarity" in blank, false);
	assert.equal("participation" in blank, false);
});

test("改写响应省略已清空的字段，不会把旧值合并回来", () => {
	const draft: Persona = {
		id: "",
		name: base.name,
		identity: base.identity,
		style: "自然简短",
		greeting: base.greeting,
		familiarity: "先保持客气，有共同话题再聊开。",
	};
	const edited = { ...base, ...personaDraftPatch(draft) };
	assert.equal(edited.id, base.id);
	assert.equal(edited.humor, undefined);
	assert.equal(edited.familiarity, "先保持客气，有共同话题再聊开。");
	const cleared = { ...base, ...personaDraftPatch({ ...draft, humor: "用奇怪的比喻", familiarity: undefined }) };
	assert.equal(cleared.humor, "用奇怪的比喻");
	assert.equal(cleared.familiarity, undefined);
});

test("清空自带人设的相处细节，不会被当成只换音色", () => {
	assert.equal(sameCard({ ...base, humor: "" }, base), false);
	assert.equal(sameCard({ ...base, familiarity: "　" }, base), false);
	assert.equal(sameCard({ ...base, humor: "" }, { ...base, humor: undefined }), true);
});

test("每项相处细节可独立填写 500 个 Unicode 码点，不截掉导入的内容", () => {
	const full = "🐳".repeat(500);
	assert.equal(personaDetailsTooLong({ humor: full, familiarity: full }), false);
	assert.equal(personaDetailsTooLong({ humor: `${full}尾` }), true);
	assert.equal(personaDetailsTooLong({ familiarity: `${full}尾` }), true);
	const over = `${full}尾`;
	const imported = personaFromCard(JSON.stringify({ name: "小鲸", identity: "爱吃饭", humor: over, familiarity: over }), base);
	assert.equal(imported.humor, over);
	assert.equal(imported.familiarity, over);
	assert.equal(personaDetailsTooLong(imported), true);
});

test("普通图片和不完整的卡会被拒绝", () => {
	assert.equal(cardFromPng(Buffer.concat([Buffer.alloc(8), chunk("IEND", Buffer.alloc(0))])), undefined);
	for (const json of ["", "[]", "null", '{"name":"只有名字"}']) assert.throws(() => personaFromCard(json, base), /角色卡/);
});
