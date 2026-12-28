import { language, load } from "#admin/shared/i18n/i18n.ts";
import { plain } from "#admin/shared/lib/plain.ts";

if (plain()) document.getElementById("look")?.remove();

// 主程序和译文同时下载，都到了再显示。
const app = import("./app.tsx");
await load(language());
(await app).start();
