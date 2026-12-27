import type { Plugin } from "#admin/entities/plugin/model/types.ts";

/** 必填的设置还没有填完 */
export const incomplete = (p: Plugin) =>
	p.manifest.config?.some((f) => f.required && !p.secrets.includes(f.key) && !p.settings.config[f.key]);
