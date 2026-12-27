import { type ReactNode, useState } from "react";
import type { Release } from "#admin/entities/plugin/model/types.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Scroll } from "#admin/shared/ui/scroll.tsx";
import { aboutRelease, grouped, notesOf } from "../lib/releases.ts";

/**
 * 很多版本的列表：上面固定查找，下面按大版本分组滚动。给出 onPick 时整行用来选择，
 * 否则点说明看全文，action 是右边的按钮
 */
export function VersionList({
	versions,
	latest,
	picked,
	onPick,
	action,
	className,
}: {
	versions: Release[];
	latest?: string;
	picked?: string;
	onPick?: (version: string) => void;
	action?: (release: Release) => ReactNode;
	className?: string;
}) {
	const language = useLanguage();
	const [query, setQuery] = useState("");
	const [open, setOpen] = useState("");
	const groups = grouped(versions, query, language);
	return (
		<div className="overflow-hidden rounded-[22px] bg-paper">
			<input
				type="search"
				aria-label="找版本"
				placeholder="找版本号，或改了什么"
				autoComplete="off"
				value={query}
				onChange={(e) => setQuery(e.currentTarget.value)}
				className="block h-11.5 w-full rounded-t-[22px] bg-transparent px-4 text-base outline-offset-[-3px] md:text-[15px]"
			/>
			<Scroll
				role="group"
				aria-label="版本"
				className={cn("border-sky border-t-2", className)}
				// 在浮层和对话框里也能滚动
				onWheel={(e) => e.stopPropagation()}
				onTouchMove={(e) => e.stopPropagation()}
			>
				{groups.length === 0 && <p className="px-4 py-3.5 text-mut text-sm">没有这样的版本。</p>}
				{groups.map(([major, list]) => (
					<section key={major} aria-label={major}>
						<h4 className="sticky top-0 z-1 flex justify-between bg-[color-mix(in_srgb,var(--sky)_45%,var(--paper))] px-4 py-1 text-[13px]/5 text-mut">
							{major}
							<span>{list.length} 个</span>
						</h4>
						{list.map((r) => {
							const on = r.version === picked;
							const notes = notesOf(r, language);
							const head = (
								<span className="flex flex-wrap items-baseline gap-x-2.5">
									<b className="font-semibold text-base">{r.version}</b>
									<span className={cn("text-[13px]/5", on ? "text-plum" : "text-mut")}>{aboutRelease(r, latest)}</span>
								</span>
							);
							if (onPick)
								return (
									<button
										key={r.version}
										type="button"
										aria-pressed={on}
										disabled={r.blocked}
										onClick={() => onPick(r.version)}
										className="block min-h-14 w-full px-4 py-1.5 text-left outline-offset-[-3px] transition-colors enabled:not-aria-pressed:hover:bg-off disabled:opacity-60 aria-pressed:bg-sun aria-pressed:text-plum"
									>
										{head}
										{notes && <span className="wrap-anywhere line-clamp-2 text-[13px]/5">{notes}</span>}
									</button>
								);
							return (
								<div key={r.version} className="flex min-h-14 items-center gap-2 py-1.5 pr-2 pl-4 transition-colors hover:bg-off">
									<div className="min-w-0 flex-1">
										{head}
										{notes && (
											<button
												type="button"
												aria-expanded={open === r.version}
												onClick={() => setOpen(open === r.version ? "" : r.version)}
												className={cn(
													"wrap-anywhere block w-full rounded-md text-left text-[13px]/5 text-mut",
													open !== r.version && "truncate",
												)}
											>
												{notes}
											</button>
										)}
									</div>
									{action?.(r)}
								</div>
							);
						})}
					</section>
				))}
			</Scroll>
		</div>
	);
}
