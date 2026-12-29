import assert from "node:assert/strict";
import { test } from "node:test";
import { parseAppLink, pickLocale } from "#widget/shared/app-link.ts";

test("只接受直接路径和当前站点的 #mofubot-app= 链接", () => {
	assert.equal(parseAppLink("/pad/board~room-1", "https://site.example/chat"), "/pad/board~room-1");
	assert.equal(
		parseAppLink("https://site.example/#mofubot-app=%2Fpad%2Fboard~room-1%3Fmode%3Dplay", "https://site.example/chat"),
		"/pad/board~room-1?mode=play",
	);
	assert.equal(parseAppLink("https://other.example/#mofubot-app=%2Fpad%2Fboard~room-1", "https://site.example/chat"), null);
	assert.equal(parseAppLink("https://site.example/#mofubot-app=javascript:alert(1)", "https://site.example/"), null);
	assert.equal(parseAppLink("https://site.example/about", "https://site.example/"), null);
	assert.equal(parseAppLink("", "https://site.example/"), null);
});

test("按语言代码和主语言前缀选取译文", () => {
	assert.equal(pickLocale("Pad", { zh: "画板", ja: "お絵かき" }, "zh-CN"), "画板");
	assert.equal(pickLocale("Pad", { "zh-tw": "畫板", zh: "画板" }, "zh-TW"), "畫板");
	assert.equal(pickLocale("Pad", { ja: "お絵かき" }, "en-US"), "Pad");
});
