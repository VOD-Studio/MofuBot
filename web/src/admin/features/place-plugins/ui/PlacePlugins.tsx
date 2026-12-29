import { type ReactNode, useState } from "react";
import { channelTag } from "#admin/entities/plugin/lib/channels.ts";
import { named } from "#admin/entities/plugin/lib/text.ts";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";
import { PluginIcon } from "#admin/entities/plugin/ui/PluginIcon.tsx";
import { change, useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Toggle } from "#admin/shared/ui/field.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { excludedByChannel, usable, type Where } from "../lib/usable.ts";

/** 在一个渠道里用哪些插件，改了就生效。more 是展开后的内容，没有时不能展开 */
export function PlacePlugins({
	where,
	help,
	first,
	more,
}: {
	where: Where;
	help?: ReactNode;
	/** 排在插件前面的行 */
	first?: ReactNode;
	more?: (plugin: Plugin) => { hint: string; content: ReactNode } | undefined;
}) {
	const path = `places/${where.platform ?? where.site}/plugins`;
	const off = new Set(useData<{ off: string[] }>(path).off);
	const all = useData<{ plugins: Plugin[] }>("plugins").plugins;
	const plugins = all.filter((p) => usable(p, where));
	const skipped = all.filter((p) => excludedByChannel(p, where));
	const turn = (list: Plugin[], on: boolean) => change("PUT", path, { plugins: list.map((p) => p.manifest.id), on });
	const language = useLanguage();
	const some = plugins.some((p) => !off.has(p.manifest.id));
	return (
		<Card
			tone="off"
			title="这里用的插件"
			help={
				<>
					<p>关掉以后，它的命令和功能在这里都不能用，别的渠道照旧。</p>
					<p>新装的插件默认能用。</p>
					{help}
				</>
			}
			actions={
				plugins.length > 1 && (
					<Button kind="plain" className="-my-2 hover:bg-paper" onClick={() => turn(plugins, !some)}>
						{some ? "全部关掉" : "全部打开"}
					</Button>
				)
			}
		>
			<ul className="flex flex-col gap-1">
				{first}
				{plugins.map((p) => {
					const { id, name, channels } = p.manifest;
					const on = !off.has(id);
					const extra = on ? more?.(p) : undefined;
					const limit = channelTag(channels);
					return (
						<Fold
							key={id}
							media={<PluginIcon plugin={p.manifest} size={34} />}
							title={name}
							badge={limit && <Tag tone="sky">{limit}</Tag>}
							hint={[named(p.manifest, language), on ? (extra?.hint ?? gives(p)) : "这里不用"].filter(Boolean).join("，")}
							dim={!on}
							end={<Toggle aria-label={`在这里用 ${name}`} value={on} onChange={(next) => turn([p], next)} />}
						>
							{extra?.content}
						</Fold>
					);
				})}
			</ul>
			{plugins.length === 0 && !first && <Hint>还没有在这里能用的插件。</Hint>}
			{skipped.length > 0 && <Hint>{`已跳过不支持此渠道的插件：${skipped.map((p) => p.manifest.name).join("、")}。`}</Hint>}
		</Card>
	);
}

function gives({ capabilities: { commands, tools } }: Plugin) {
	if (commands?.length) return `${commands.length} 条命令`;
	return tools?.length ? `${tools.length} 个工具` : "没有命令";
}

/** 可以展开的一行，没有 children 时不能展开 */
export function Fold({
	media,
	title,
	badge,
	hint,
	end,
	dim,
	children,
}: {
	media: ReactNode;
	title: string;
	badge?: ReactNode;
	hint: string;
	end?: ReactNode;
	dim?: boolean;
	children?: ReactNode;
}) {
	const [open, setOpen] = useState(false);
	const shown = open && Boolean(children);
	const text = (
		<>
			<span className={cn("grid size-10 shrink-0 place-items-center transition-opacity", dim && "opacity-45")}>{media}</span>
			<span className="min-w-0 flex-1">
				<span className="flex flex-wrap items-center gap-1.5">
					<span className="truncate font-cute text-[17px]/6">{title}</span>
					{badge}
				</span>
				<span className="flex items-center text-mut text-sm">
					<span className="truncate">{hint}</span>
					{children && (
						<Icon
							name="next"
							size={16}
							className={cn("shrink-0 transition-transform duration-300 ease-spring", shown && "rotate-90")}
						/>
					)}
				</span>
			</span>
		</>
	);
	const row = "flex min-h-14 min-w-0 flex-1 items-center gap-2.5 rounded-2xl text-left";
	return (
		<li>
			<div className="flex items-center gap-2.5">
				{children ? (
					<button type="button" aria-expanded={shown} onClick={() => setOpen(!shown)} className={row}>
						{text}
					</button>
				) : (
					<div className={row}>{text}</div>
				)}
				{end}
			</div>
			{shown && <div className="pb-3 pl-12.5">{children}</div>}
		</li>
	);
}
