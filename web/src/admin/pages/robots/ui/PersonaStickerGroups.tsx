import type { StickerLibrary } from "#admin/entities/sticker/model/types.ts";
import { useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Field } from "#admin/shared/ui/field.tsx";

const ownGroups = (): [string, string][] => [
	["builtin", "自带的"],
	["mofu", "莫芙的贴纸"],
	["upload", "自己上传的"],
	["chat", "群里收集的"],
];

/** 人设优先使用的表情包组：不选时使用全部已启用的分组；选了之后本地有图时只从这些组里挑 */
export function PersonaStickerGroups({ value, onChange }: { value: string[]; onChange: (next: string[]) => void }) {
	const library = useData<StickerLibrary>("stickers");
	const options: { id: string; title: string }[] = [
		...ownGroups()
			.filter(([id]) => library.stickers.some((s) => s.groups.includes(id)) || value.includes(id))
			.map(([id, title]) => ({
				id,
				title,
			})),
		...(library.packs ?? []).map((p) => ({ id: p.id, title: p.title })),
		...library.kits.flatMap((k) => k.packs.map((p) => ({ id: p.id, title: p.title }))),
	];
	const matchesRule = (optId: string, rule: string) => rule === optId || (!rule.includes("#") && optId.startsWith(`${rule}#`));
	const known = (rule: string) => options.some((o) => matchesRule(o.id, rule));
	const pendingKits = value.filter((v) => v.startsWith("https://") && !known(v));
	const toggle = (id: string) => {
		const matched = value.some((r) => matchesRule(id, r));
		if (!matched) {
			onChange([...value, id]);
			return;
		}
		const next = value.flatMap((r) =>
			!r.includes("#") && id.startsWith(`${r}#`)
				? options.filter((o) => o.id.startsWith(`${r}#`) && o.id !== id).map((o) => o.id)
				: r === id
					? []
					: [r],
		);
		onChange([...new Set(next)]);
	};
	return (
		<Field
			label="专属表情包组"
			help={
				value.length > 0
					? "已选组有可用表情时只从中挑选；让它接待时会自动启用默认在线套组。"
					: "不选时使用表情库里全部已启用的分组。"
			}
		>
			{options.length > 0 && (
				<div className="flex flex-wrap gap-2">
					{options.map((opt) => {
						const picked = value.some((r) => matchesRule(opt.id, r));
						return (
							<button
								key={opt.id}
								type="button"
								aria-pressed={picked}
								onClick={() => toggle(opt.id)}
								className={cn(
									"min-h-9 rounded-2xl px-3.5 py-1.5 text-sm transition-colors",
									picked ? "bg-sky-deep text-[#43355f]" : "bg-off text-mut hover:bg-sky/50",
								)}
							>
								{opt.title}
							</button>
						);
					})}
				</div>
			)}
			{pendingKits.length > 0 && <Hint>让它接待时会自动同步默认套组，之后就能在这里单独勾选。</Hint>}
		</Field>
	);
}
