import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Tag } from "#admin/shared/ui/display.tsx";
import type { CapabilityGroup, CapabilityItem } from "../lib/gives.ts";

export function CapabilityDescriptions({ groups }: { groups: CapabilityGroup[] }) {
	const language = useLanguage();
	return (
		<ul className="flex flex-col gap-3">
			{groups.map((group) => (
				<li key={group.id} className="wrap-anywhere">
					<h3 className="font-cute text-base/6">{group.tag}</h3>
					<CapabilityBody text={group.text} items={group.items?.(language)} />
				</li>
			))}
		</ul>
	);
}

export function CapabilityBody({ text, items }: { text?: string; items?: CapabilityItem[] }) {
	return (
		<>
			{text && <p className="wrap-anywhere text-mut text-sm">{text}</p>}
			{items && items.length > 0 && (
				<ul className="flex flex-col gap-1.5">
					{items.map(({ id, name, text, place, admin, confirm, command }) => (
						<li key={id} className="wrap-anywhere text-sm">
							{command ? <code className="font-mono font-semibold">{name}</code> : <span className="font-medium">{name}</span>}
							{place && <span className="ml-2 text-mut">{place}</span>}
							{admin && (
								<Tag className="ml-1.5" tone="lemon">
									管理员
								</Tag>
							)}
							{confirm && <span className="ml-1.5 text-bad">先问本人</span>}
							{text && <p className="text-mut">{text}</p>}
						</li>
					))}
				</ul>
			)}
		</>
	);
}
