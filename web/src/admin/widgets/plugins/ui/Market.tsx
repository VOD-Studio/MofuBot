import { Suspense, useState } from "react";
import { about, spoken } from "#admin/entities/plugin/lib/text.ts";
import type { Market, Offer, Plugin } from "#admin/entities/plugin/model/types.ts";
import { change, useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { lines } from "#admin/shared/lib/lines.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Popover, PopoverAnchor, PopoverContent } from "#admin/shared/ui/base/popover.tsx";
import { Button } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Area, Field } from "#admin/shared/ui/field.tsx";
import { Die, Icon } from "#admin/shared/ui/icon.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { pickTone } from "#admin/shared/ui/tone.ts";
import { details, gives } from "../lib/gives.ts";
import { official, origin, trust } from "../lib/market.ts";
import { aboutRelease, notesOf } from "../lib/releases.ts";
import { Titled } from "./Installed.tsx";
import { Section } from "./Section.tsx";
import { VersionList } from "./VersionList.tsx";

/** 同一个插件可能在几个目录里都有 */
export const keyOf = (o: Offer) => `${o.source} ${o.id}`;
export type From = "all" | "official" | "others";
const isOfficial = (o: Offer) => o.source === "bundled" || o.source === official;

/** 市场里的插件，每行一个 */
export function Shelf({
	market,
	query,
	from,
	chosen,
	onChoose,
}: {
	market: Market;
	query: string;
	from: From;
	chosen?: Offer;
	onChoose: (key: string) => void;
}) {
	const language = useLanguage();
	const word = query.trim().toLowerCase();
	// 可以更新的和没装过的排在前面
	const order = (o: Offer) => (o.update ? 0 : o.installed ? 2 : 1);
	const list = market.plugins.toSorted((a, b) => order(a) - order(b));
	const found = list.filter((o) => {
		if (from !== "all" && isOfficial(o) !== (from === "official")) return false;
		const names = Object.values(o.locales ?? {}).map((text) => `${text.name} ${text.description}`);
		return `${o.id} ${o.name} ${o.description} ${names.join(" ")}`.toLowerCase().includes(word);
	});
	return (
		<>
			{market.sources.map((s) => s.error && <Problem key={s.url}>{`${origin(s.url)} 读不到：${s.error}`}</Problem>)}
			{found.length === 0 && (
				<p className="rounded-3xl bg-off px-5 py-8 text-center text-mut">
					{market.plugins.length === 0 ? "还没有可以安装的插件。" : "没有找到这样的插件。"}
				</p>
			)}
			<ul className="flex flex-col gap-2">
				{found.map((o) => {
					const on = o === chosen;
					return (
						<li key={keyOf(o)}>
							<button
								type="button"
								aria-pressed={on}
								onClick={() => onChoose(keyOf(o))}
								className={cn(
									"flex min-h-19.5 w-full items-center gap-4 rounded-[28px] px-4 py-3 text-left",
									pickTone(on ? "sky" : "off", on),
								)}
							>
								<Die name={o.name} size={48} className="wiggle" />
								<span className="min-w-0 flex-1">
									<span className="block truncate font-cute text-[19px]/6.5">
										<Titled name={o.name} version={o.version} />
									</span>
									<span className="line-clamp-2 text-mut text-sm">{about(o, language)}</span>
								</span>
								<span className="flex shrink-0 flex-wrap justify-end gap-1.5 max-sm:hidden">
									{gives(o.capabilities, o.pages, true)
										.slice(0, 3)
										.map((name) => (
											<Tag key={name} tone="paper">
												{name}
											</Tag>
										))}
								</span>
								{o.update ? (
									<Tag tone="lemon">有新版</Tag>
								) : (
									o.installed && (!o.installed_from || o.installed_from === o.source) && <Tag tone="mint">已安装</Tag>
								)}
							</button>
						</li>
					);
				})}
			</ul>
		</>
	);
}

/** 选中的插件，挑一个版本安装 */
export function OfferCard({ offer: o, onInstalled }: { offer: Offer; onInstalled: (id: string) => void }) {
	const language = useLanguage();
	const [version, setVersion] = useState(o.update || (o.installed_from === o.source && o.installed) || o.version);
	const release = o.versions.find((r) => r.version === version) ?? o;
	const mine = o.installed !== "" && (!o.installed_from || o.installed_from === o.source);
	const languages = spoken(o);
	const more = details(o.capabilities, o.pages, language);
	const install = async () => {
		await change<Plugin>("POST", "market/install", { source: o.source, id: o.id, version });
		toast(`已安装 ${o.name} ${version}`);
		if (!o.installed) onInstalled(o.id);
	};
	const replacing = o.installed !== "" && !mine;
	const warning = o.source === "bundled" || mine ? "" : trust();
	return (
		<Card
			dotted
			tape
			title={o.name}
			hint={
				<>
					<p>{about(o, language)}</p>
					<p className="text-[13px]/5">
						{[origin(o.source), o.author !== "MofuBot" && o.author, languages && `说明有 ${languages}`]
							.filter(Boolean)
							.join("，")}
						{o.homepage && (
							<>
								{" "}
								<a href={o.homepage} target="_blank" rel="noreferrer" className="rounded-md underline underline-offset-4">
									主页
								</a>
							</>
						)}
					</p>
				</>
			}
		>
			<Section title="装哪个版本" end={o.versions.length > 1 && `共 ${o.versions.length} 个`}>
				<VersionPicker offer={o} value={version} onChange={setVersion} />
			</Section>
			{more.length > 0 && (
				<Section title="装上以后多了什么">
					<ul className="wrap-anywhere text-[15px]/6.5">
						{more.map((line) => (
							<li key={line}>{line}</li>
						))}
					</ul>
				</Section>
			)}
			<Hint>
				{!o.network ? "作者没有写明是否联网。" : o.network.length > 0 ? `会联网：${o.network.join("，")}。` : "不联网。"}
				它是在服务器上运行的程序，只装你信任的。
			</Hint>
			{mine && o.installed === version ? (
				<Tag tone="mint" className="h-11 justify-center rounded-2xl font-cute text-base">
					已安装 {version}
				</Tag>
			) : (
				<Button
					kind="primary"
					disabled={release.blocked}
					confirm={
						replacing
							? `已经装了同名的插件，来自${origin(o.installed_from)}。换成这一份会先停用，原来的配置和密钥会清空，保存的数据会留给它用。${warning}`
							: warning || undefined
					}
					onClick={install}
				>
					{replacing ? `换成这份 ${version}` : mine ? `换成 ${version}` : `安装 ${version}`}
				</Button>
			)}
			{release.blocked ? (
				<Problem>{`这一版要 MofuBot ${release.min_mofubot} 以上，先更新 MofuBot。`}</Problem>
			) : (
				!o.installed && <Hint>装好先不启用，设好谁可以用再打开。</Hint>
			)}
		</Card>
	);
}

/** 一行显示选中的版本，点开是浮在上面的列表 */
function VersionPicker({ offer: o, value, onChange }: { offer: Offer; value: string; onChange: (version: string) => void }) {
	const language = useLanguage();
	const [open, setOpen] = useState(false);
	const release = o.versions.find((r) => r.version === value) ?? o;
	const notes = notesOf(release, language);
	const many = o.versions.length > 1;
	const shown = (
		<>
			<span className="min-w-0 flex-1">
				<span className="flex flex-wrap items-baseline gap-x-2.5">
					<b className="font-semibold text-[17px]">{release.version}</b>
					<span className="text-[13px]/5 text-mut">{aboutRelease(release, o.version)}</span>
				</span>
				{notes && <span className="wrap-anywhere line-clamp-2 text-[13px]/5 text-mut">{notes}</span>}
			</span>
			{many && (
				<Icon
					name="next"
					size={20}
					className={cn("rotate-90 transition-transform duration-300 ease-spring", open && "-rotate-90")}
				/>
			)}
		</>
	);
	const box = "flex min-h-14 w-full items-center gap-3 rounded-[22px] bg-paper px-4 py-2.5 text-left";
	if (!many) return <div className={box}>{shown}</div>;
	return (
		<Popover open={open} onOpenChange={setOpen}>
			<PopoverAnchor asChild>
				<button
					type="button"
					aria-haspopup="dialog"
					aria-expanded={open}
					aria-label={`版本 ${release.version}，点开换一个`}
					// 展开时点它，浮层先因为点了外面而收起，不能再打开
					onPointerDown={(e) => open && e.preventDefault()}
					onClick={() => setOpen(!open)}
					data-version-picker
					className={cn(box, "transition-colors hover:bg-lilac")}
				>
					{shown}
				</button>
			</PopoverAnchor>
			<PopoverContent
				aria-label="版本"
				collisionPadding={12}
				// 手机上一打开就聚焦会弹出键盘，挡住列表
				onOpenAutoFocus={(e) => matchMedia("(pointer: coarse)").matches && e.preventDefault()}
				onInteractOutside={(e) => e.target instanceof Element && e.target.closest("[data-version-picker]") && e.preventDefault()}
				className="w-(--radix-popover-trigger-width) overflow-hidden"
			>
				<VersionList
					versions={o.versions}
					latest={o.version}
					picked={value}
					onPick={(version) => {
						onChange(version);
						setOpen(false);
					}}
					// 版本多时高度固定，边找边变高变矮会晃
					className={cn(
						"max-h-[min(18.5rem,calc(var(--radix-popover-content-available-height)-3rem))]",
						o.versions.length > 5 && "h-74",
					)}
				/>
			</PopoverContent>
		</Popover>
	);
}

/** 从哪些目录找插件 */
export function Sources({ market: { sources } }: { market: Market }) {
	const [open, setOpen] = useState(false);
	const others = sources.filter((s) => s.url !== official).length;
	const known = [sources.some((s) => s.url === official) && "官方目录", others > 0 && `另外 ${others} 个`].filter(Boolean);
	return (
		<Card
			tone="off"
			title="插件目录"
			hint={known.join("，") || "现在只有自带的插件"}
			actions={<Button onClick={() => setOpen(true)}>管理</Button>}
		>
			{open && (
				<Suspense>
					<SourcesDialog onClose={() => setOpen(false)} />
				</Suspense>
			)}
		</Card>
	);
}

function SourcesDialog({ onClose }: { onClose: () => void }) {
	const { sources } = useData<Market>("market");
	const [text, setText] = useState(() => lines.from(sources.map((s) => s.url)));
	const urls = lines.to(text).map((url) => url.trim());
	return (
		<Dialog title="插件目录" onClose={onClose} onSave={() => change("PUT", "market/sources", { sources: urls })}>
			<Field label="从哪里找插件" note="每行一个 https 地址。插件由目录的作者负责，只填你信任的。">
				<Area rows={3} value={text} placeholder="https://example.com/plugins.json" onChange={setText} />
			</Field>
			{!urls.includes(official) && (
				<Button className="self-start" onClick={() => setText(lines.from([...urls, official]))}>
					填入官方目录
				</Button>
			)}
		</Dialog>
	);
}
