import { read } from "./site.ts";

export type Preset = { avatar: string; name: string; greeting: string; identity: string };

/** 从服务端源码读出内置人设，增删人设后网站自动跟上。缺内容或和头像对不上时构建失败。 */
export function presets(avatars: string[]): Preset[] {
	const list = ["persona.go", "presets.go"].flatMap((file) =>
		[...read(`internal/persona/${file}`).matchAll(/\n(\t+)(?:return Persona)?\{\n(\t+ID: [\s\S]*?\n)\1\}/g)].map(
			([, , block = ""]) => {
				const field = (name: string): string => {
					const raw = new RegExp(`\\b${name}:\\s+("(?:[^"\\\\]|\\\\.)*")`).exec(block)?.[1];
					if (!raw) throw new Error(`内置人设缺少 ${name}：${block.slice(0, 80)}`);
					return JSON.parse(raw);
				};
				const avatar = /builtinAvatar\("(\w+)"\)/.exec(block)?.[1] ?? "";
				return { avatar, name: field("Name"), greeting: field("Greeting"), identity: field("Identity") };
			},
		),
	);
	const names = (all: string[]) => all.toSorted().join();
	if (names(list.map((p) => p.avatar)) !== names(avatars)) throw new Error("内置人设和头像文件对不上");
	return list;
}
