import { Die, Icon, iconNamed } from "#admin/shared/ui/icon.tsx";
import type { Described } from "../model/types.ts";

/** 插件的图标，没有写或者不认识时用首字母 */
export function PluginIcon({ plugin, size = 48 }: { plugin: Described; size?: number }) {
	const icon = iconNamed(plugin.icon);
	return icon ? (
		<Icon name={icon} size={size + 6} className="wiggle" />
	) : (
		<Die name={plugin.name} size={size} className="wiggle" />
	);
}
