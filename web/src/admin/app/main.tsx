import { load } from "#admin/shared/i18n/i18n.ts";

// 界面文字在模块加载时就已确定，译文要先读到。
await load();
await import("./app.tsx");
