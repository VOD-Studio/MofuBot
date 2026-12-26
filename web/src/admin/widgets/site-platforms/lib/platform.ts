import type { IconName } from "#admin/shared/ui/icon.tsx";
import type { Platform, PlatformAccount, PlatformKind } from "../model/types.ts";

const ICONS: Record<string, IconName> = { telegram: "plane", qq: "penguin", weixin: "bubbles", api: "program" };
export const iconOf = (kind: string) => ICONS[kind] ?? "chat";

/** 正在进行的操作：填写账号、扫码，或显示刚生成的密钥 */
export type Doing =
	| { type: "edit"; kind: PlatformKind; value: PlatformAccount; existing?: Platform }
	| { type: "scan"; kind: PlatformKind; platform?: Platform }
	| { type: "key"; name: string; key: string };

export const blank = (kind: PlatformKind): PlatformAccount => ({
	id: "",
	kind: kind.id,
	name: kind.label,
	enabled: true,
	direct: "all",
	groups: true,
	config: Object.fromEntries(kind.fields.map((f) => [f.id, ""])),
});
