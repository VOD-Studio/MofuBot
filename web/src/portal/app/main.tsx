import { language, load } from "#admin/shared/i18n/i18n.ts";

// 主程序和译文同时下载，都到了再显示。
const app = import("./portal.tsx");
await load(language());
(await app).start();
