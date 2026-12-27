import type { IconName } from "#admin/shared/ui/icon.tsx";
import type { Platform, PlatformAccount, PlatformKind, Platforms } from "../model/types.ts";

const ICONS: Record<string, IconName> = { telegram: "plane", qq: "penguin", weixin: "bubbles", api: "program" };
export const iconOf = (kind: string) => ICONS[kind] ?? "chat";

export const STATES = {
	off: { tone: "off", label: "已停用" },
	connecting: { tone: "lemon", label: "连接中" },
	online: { tone: "mint", label: "已连接" },
	error: { tone: "pink", label: "没连上" },
} as const;
/** 对外接口要等程序来取消息才算连上 */
export const stateOf = (p: Platform, kind?: PlatformKind) =>
	p.status.state === "connecting" && kind?.key ? { tone: "lemon" as const, label: "等程序来取" } : STATES[p.status.state];

export const blank = (kind: PlatformKind): PlatformAccount => ({
	id: "",
	kind: kind.id,
	persona_id: "",
	name: kind.label,
	enabled: true,
	direct: "all",
	groups: true,
	stickers: true,
	remember: true,
	day_messages: 0,
	day_pictures: 0,
	config: Object.fromEntries(kind.fields.map((f) => [f.id, ""])),
});
/** 保存时要交回去的部分 */
export const accountOf = ({
	id,
	kind,
	persona_id,
	name,
	enabled,
	direct,
	groups,
	stickers,
	remember,
	day_messages,
	day_pictures,
	config,
}: PlatformAccount): PlatformAccount => ({
	id,
	kind,
	persona_id,
	name,
	enabled,
	direct,
	groups,
	stickers,
	remember,
	day_messages,
	day_pictures,
	config,
});

/** 正在连接时多看几眼 */
export const pollPlatforms = ({ platforms }: Platforms) =>
	platforms.some((p) => p.status.state === "connecting") ? 2_000 : 10_000;
