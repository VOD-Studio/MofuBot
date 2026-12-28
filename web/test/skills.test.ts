import assert from "node:assert/strict";
import { test } from "node:test";
import type { ConversationSkill } from "#admin/entities/connection/model/types.ts";
import { draftOf, editSkills, importSkill, MAX_SKILLS } from "#admin/widgets/skills/model/skills.ts";

const markdown = (name: string) => `---\nname: ${name}\ndescription: A short guide\n---\n\n1. Read the conversation.\n`;
const skill = (name: string): ConversationSkill => ({
	...draftOf(),
	name,
	description: "A short guide",
	markdown: markdown(name),
});

test("创建默认停用，只提交正文和使用范围；总数上限包含内置技能", () => {
	const builtin = { ...skill("mofubot-persona"), builtin: true };
	const draft = { ...draftOf(), markdown: markdown("recap") };
	assert.deepEqual(editSkills([builtin], { kind: "add", draft }), [
		builtin,
		{ markdown: markdown("recap"), enabled: false, access: "admins", sites: [], people: [], rooms: [] },
	]);
	const others = Array.from({ length: MAX_SKILLS - 1 }, (_, i) => skill(`guide-${i}`));
	assert.deepEqual(editSkills([builtin, ...others.slice(1)], { kind: "add", draft }).at(-1), draft);
	assert.throws(() => editSkills([builtin, ...others], { kind: "add", draft }), /最多保存 32 个技能/);
});

test("已有技能按当前名称更改，已经移除的目标不会影响同一位置的另一个技能", () => {
	const first = skill("recap");
	const other = skill("second");
	const draft = { ...draftOf(first), markdown: markdown("renamed"), rooms: ["site/room"] };
	assert.deepEqual(editSkills([other, first], { kind: "edit", name: first.name, draft }), [other, draft]);
	assert.deepEqual(editSkills([other, first], { kind: "remove", name: first.name }), [other]);
	assert.throws(() => editSkills([other], { kind: "remove", name: first.name }), /已不存在/);
});

test("内置技能的范围和启用可以保存，正文不会被替换", () => {
	const builtin = { ...skill("mofubot-persona"), builtin: true };
	const draft = { ...draftOf(builtin), markdown: "different", sites: ["site"], enabled: true };
	const [saved] = editSkills([builtin], { kind: "edit", name: builtin.name, draft });
	assert.deepEqual(saved, { ...draft, name: builtin.name, builtin: true, markdown: builtin.markdown });
	assert.throws(() => editSkills([builtin], { kind: "remove", name: builtin.name }), /不能删除内置/);
});

test("导入和粘贴都按 UTF-8 字节限制大小，无法解码的文件不会变成乱码", async () => {
	assert.equal(await importSkill(new Blob(["\uFEFF", markdown("recap")])), markdown("recap"));
	await assert.rejects(importSkill(new Blob([Uint8Array.of(0xff)])), /UTF-8/);
	const fit = `${"莫".repeat(10_922)}ab`;
	assert.equal(await importSkill(new Blob([fit])), fit);
	await assert.rejects(importSkill(new Blob([fit, "c"])), /32 KiB/);
	assert.throws(() => editSkills([], { kind: "add", draft: { ...draftOf(), markdown: `${fit}c` } }), /32 KiB/);
});
