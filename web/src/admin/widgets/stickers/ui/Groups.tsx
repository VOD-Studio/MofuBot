import { type ReactNode, useState } from "react";
import type { StickerKit, StickerLibrary } from "#admin/entities/sticker/model/types.ts";
import { amend, change } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { useSettled } from "#admin/shared/ui/action.ts";
import { Button } from "#admin/shared/ui/base/button.tsx";
import { Dialog as BaseDialog, DialogContent, DialogTitle, DialogTrigger } from "#admin/shared/ui/base/dialog.tsx";
import { Mini } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint, Problem } from "#admin/shared/ui/display.tsx";
import { Area, Check, Field, Toggle } from "#admin/shared/ui/field.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Count } from "#admin/shared/ui/number.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Scroll } from "#admin/shared/ui/scroll.tsx";
import { PRESET_GROUPS } from "../model/presets.ts";

interface GroupFilter {
	data: StickerLibrary;
	only: string;
	onOnly: (id: string) => void;
}

/** 管理分组不会改变列表高度；点分组名之后回到筛选结果 */
export function GroupTools({ children, foot, data, only, onOnly }: GroupFilter & { children: ReactNode; foot: ReactNode }) {
	const [open, setOpen] = useState(false);
	return (
		<BaseDialog open={open} onOpenChange={setOpen}>
			<DialogTrigger asChild>
				<Button variant="cool" className={cn("px-3 max-sm:px-2 max-sm:text-base", only && "bg-sky-deep")}>
					分组和套组
				</Button>
			</DialogTrigger>
			<DialogContent aria-describedby={undefined}>
				<DialogTitle className="px-6 pt-6 pr-18 pb-4">分组和套组</DialogTitle>
				<Scroll inner="flex flex-col gap-4 px-6 pt-1 pb-5">
					{children}
					<Groups
						data={data}
						only={only}
						onOnly={(id) => {
							onOnly(id);
							setOpen(false);
						}}
					/>
				</Scroll>
				<div className="px-6 pt-2 pb-[max(--spacing(6),env(safe-area-inset-bottom))] [&>div]:static">{foot}</div>
			</DialogContent>
		</BaseDialog>
	);
}

/** 改表情库的设置，只改动 edit 给出的部分 */
const configure = (edit: (now: StickerLibrary) => Partial<StickerLibrary["settings"]>) =>
	amend<StickerLibrary>("stickers", (now) => ({ ...now.settings, ...edit(now) }), "sticker-settings");

/** 不在套组里的分组，没有表情的不列出 */
const ownGroups = (): [string, string][] => [
	["builtin", "自带的"],
	["mofu", "莫芙的贴纸"],
	["upload", "自己上传的"],
	["chat", "群里收集的"],
];

const progressOf = (kit: StickerKit) =>
	kit.syncing ? (kit.total ? `正在下载 ${kit.done}/${kit.total}` : "正在读取") : kit.error ? "同步失败，稍后自动重试" : "";

/** 表情包组：逐组启用或停用，点名称只看那一组 */
function Groups({ data, only, onOnly }: GroupFilter) {
	const [adding, setAdding] = useState<string | null>(null);
	const { kits, packs = [], settings, stickers } = data;
	const inGroup = (id: string) => stickers.filter((s) => s.groups.includes(id));
	const own = ownGroups().filter(([id]) => stickers.some((s) => s.groups.includes(id)));
	const all = [...own.map(([id]) => id), ...packs.map((p) => p.id), ...kits.flatMap((k) => k.packs.map((p) => p.id))];
	const on = all.filter((id) => !settings.off.includes(id)).length;
	const add = async (text: string) => {
		const urls = text.split(/\s+/).filter(Boolean);
		await configure((now) => ({ kits: [...now.settings.kits, ...urls] }));
	};
	const togglePreset = (url: string) => {
		setAdding((prev) => {
			const lines = (prev ?? "").split(/\s+/).filter(Boolean);
			const next = lines.includes(url) ? lines.filter((v) => v !== url) : [...lines, url];
			return next.join("\n");
		});
	};
	const row = (id: string, title: string, extra?: ReactNode) => {
		const list = inGroup(id);
		const cover = list.find((s) => s.status === "approved") ?? list[0];
		return (
			<li key={id} className="flex min-w-0 items-center gap-2">
				<button
					type="button"
					aria-pressed={only === id}
					onClick={() => onOnly(only === id ? "" : id)}
					className={cn(
						"flex min-w-0 flex-1 items-center gap-3 rounded-3xl p-2 text-left",
						only === id ? "bg-sky-deep" : "hover:bg-paper",
					)}
				>
					{cover ? (
						<img src={`../v1/stickers/${cover.id}`} alt="" loading="lazy" className="size-11 shrink-0 object-contain" />
					) : (
						<Icon name="sticker" size={44} />
					)}
					<span className="min-w-0">
						<span className="block truncate">{title}</span>
						<span className="block text-mut text-sm">{list.length} 张</span>
					</span>
				</button>
				{extra}
				<Toggle
					value={!settings.off.includes(id)}
					onChange={(use) =>
						configure((now) => ({ off: use ? now.settings.off.filter((v) => v !== id) : [...now.settings.off, id] }))
					}
					aria-label={`启用 ${title}`}
				/>
			</li>
		);
	};
	const grid = "grid grid-cols-[repeat(auto-fill,minmax(min(100%,15rem),1fr))] gap-x-6 gap-y-2";
	const pendingLines = (adding ?? "").split(/\s+/).filter(Boolean);
	return (
		<Card
			tone="sky"
			icon="sticker"
			title="表情包组"
			hint={on ? `启用 ${on} 组，点名称筛选` : "都停用了，它不会发表情"}
			actions={<Mini icon="add" label="添加链接" onClick={() => setAdding("")} />}
		>
			{all.length > 1 && (
				<Check label="全部启用" value={on === all.length} onChange={(use) => configure(() => ({ off: use ? [] : all }))} />
			)}
			{own.length > 0 && <ul className={grid}>{own.map(([id, title]) => row(id, title))}</ul>}
			{packs.length > 0 && (
				<ul className={grid}>
					{packs.map((p) =>
						row(
							p.id,
							p.title,
							<Mini
								icon="trash"
								label="移除分组"
								confirm="移除这个表情包组？里面的表情会一起删掉。"
								onClick={() => change("DELETE", `sticker-packs/${p.id}`)}
							/>,
						),
					)}
				</ul>
			)}
			{kits.map((kit) => (
				<section key={kit.url} className="flex min-w-0 flex-col gap-2">
					<div className="flex min-h-11 items-center gap-3">
						<p className="min-w-0 flex-1 truncate text-mut text-sm">
							<a
								href={kit.credit?.url ?? kit.url}
								target="_blank"
								rel="noopener noreferrer"
								className="rounded-md underline underline-offset-4"
							>
								{kit.credit?.title ?? new URL(kit.url).host}
							</a>
							<span role="status" className="ml-2.5">
								{progressOf(kit)}
							</span>
						</p>
						<Mini
							icon="trash"
							label="移除套组"
							confirm="移除这个套组？它的表情会一起删掉。"
							onClick={() => configure((now) => ({ kits: now.settings.kits.filter((v) => v !== kit.url) }))}
						/>
					</div>
					{kit.error && <Problem>{kit.error}</Problem>}
					{kit.packs.length > 0 && <ul className={grid}>{kit.packs.map((p) => row(p.id, p.title))}</ul>}
				</section>
			))}
			{adding !== null && (
				<Dialog title="添加在线套组" saveLabel="添加" onClose={() => setAdding(null)} onSave={() => add(adding)}>
					<Hint>表情由作者托管，自动下载并保持最新，聊天窗口会带上署名。用之前请确认作者的授权。</Hint>
					<Field label="套组地址" note="支持 sticker-kit/1、表情清单 JSON、GitHub 仓库或子目录，以及 .zip 压缩包链接，一行一个。">
						<Area rows={3} value={adding} onChange={setAdding} />
					</Field>
					<section className="flex flex-col gap-3">
						<Hint>以下均为社区非商业二创，点一下填入或取消：</Hint>
						{PRESET_GROUPS.map((cat) => (
							<div key={cat.title} className="flex flex-col gap-1.5">
								<p className="text-mut text-sm">{cat.title}</p>
								<ul className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
									{cat.items.map((item) => {
										const installed = settings.kits.includes(item.url);
										const picked = pendingLines.includes(item.url);
										return (
											<li key={item.url}>
												<button
													type="button"
													disabled={installed}
													aria-pressed={picked}
													onClick={() => togglePreset(item.url)}
													className={cn(
														"flex w-full items-center gap-2.5 rounded-2xl px-3 py-2 text-left transition-colors",
														installed ? "bg-paper/60 opacity-50" : picked ? "bg-sky-deep" : "bg-paper hover:bg-sky/60",
													)}
												>
													<Icon name="sticker" size={24} />
													<span className="min-w-0 flex-1">
														<span className="block truncate text-sm">{item.label}</span>
														<span className="block truncate text-mut text-xs">{installed ? "已添加" : item.note}</span>
													</span>
												</button>
											</li>
										);
									})}
								</ul>
							</div>
						))}
					</section>
				</Dialog>
			)}
		</Card>
	);
}

export function Collect({ settings }: { settings: StickerLibrary["settings"] }) {
	const save = (patch: Partial<StickerLibrary["settings"]>) => configure(() => patch);
	const [limit, setLimit] = useSettled((max_collected: number) => save({ max_collected }));
	return (
		<Card tone="pink" className="gap-1!">
			<Check label="收集群里的表情" value={settings.collect} onChange={(collect) => save({ collect })} />
			<Count
				label="最多收集"
				help="放满后先丢掉最少用的，自己上传的不受影响。"
				step={10}
				value={limit ?? settings.max_collected}
				onChange={setLimit}
			/>
		</Card>
	);
}
