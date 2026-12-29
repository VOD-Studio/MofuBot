import { language, load } from "#admin/shared/i18n/i18n.ts";

function preferredLanguage() {
	try {
		return language();
	} catch {
		// 嵌在 Telegram Web 里时，浏览器可能不让读取本地设置。
		return language(null);
	}
}

// 主程序和译文同时下载，都到了再显示。
const app = import("./portal.tsx");
await load(preferredLanguage());
(await app).start();
