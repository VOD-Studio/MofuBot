import assert from "node:assert/strict";
import { globSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { test } from "node:test";

const src = new URL("../src", import.meta.url).pathname;
/** 从上到下排列，只能引用下面的层 */
const LAYERS = ["app", "pages", "widgets", "features", "entities", "shared"];

/** 例如 admin/widgets/songs/ui/Editor.tsx 属于 admin 的 widgets 层，业务块是 songs */
function place(path: string) {
	const [part = "", layer = "", slice = ""] = path.split("/");
	return { part, layer: LAYERS.indexOf(layer), slice };
}

test("只引用下层，同一层的业务块互不引用", () => {
	const wrong: string[] = [];
	for (const file of globSync("**/*.{ts,tsx}", { cwd: src })) {
		const from = place(file);
		const report = (path: string) => wrong.push(`${file} → ${path}`);
		if (from.part !== "common" && from.layer < 0) report("不在任何一层");
		for (const [, spec = ""] of readFileSync(join(src, file), "utf8").matchAll(
			/(?:from |import |import\()"([#.][^"]+\.tsx?)"/g,
		)) {
			const path = spec.startsWith("#") ? spec.slice(1) : join(dirname(file), spec);
			if (path.startsWith("..")) continue; // 仓库里的图标
			const to = place(path);
			if (to.part === "common") continue;
			if (to.part !== from.part || to.layer < from.layer) report(path);
			// app 和 shared 不分业务块；业务对象之间可以互相引用，例如给谁用的设置里要列出聊天室
			else if (
				to.layer === from.layer &&
				to.slice !== from.slice &&
				!["app", "entities", "shared"].includes(LAYERS[to.layer] ?? "")
			)
				report(path);
		}
	}
	assert.deepEqual(wrong, []);
});
