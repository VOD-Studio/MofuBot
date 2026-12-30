import { type ReactNode, useState } from "react";
import type { LocalStickerPack, Sticker, StickerLibrary } from "#admin/entities/sticker/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { refresh, useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Empty } from "#admin/shared/ui/display.tsx";
import { report, toast } from "#admin/shared/ui/feedback.tsx";
import { Detail } from "#admin/shared/ui/page.tsx";
import { Column, Columns, Scroll, useWide } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { pickTone, toneAt } from "#admin/shared/ui/tone.ts";
import { nameOf, tabs } from "../lib/tabs.ts";
import { Editor } from "./Editor.tsx";
import { Collect, GroupTools } from "./Groups.tsx";

/** 每次多显示的张数，避免一次加载几百张动图 */
const PAGE = 60;

/** 表情库，所有机器人共用。children 和 foot 是分组里的专属设置及其保存按钮 */
export function StickersTab({ children, foot }: { children: ReactNode; foot: ReactNode }) {
	const data = useData<StickerLibrary>("stickers", ({ kits }) => kits.some((k) => k.syncing) && 3000);
	const [limit, setLimit] = useState(PAGE);
	const [picked, setPicked] = useState<Sticker["status"] | null>(null);
	const [group, setGroup] = useState("");
	const [chosen, setChosen] = useState("");
	const [progress, setProgress] = useState("");
	const wide = useWide();
	const { off } = data.settings;
	// 组被移除或清空后回到全部
	const grouped = group ? data.stickers.filter((s) => s.groups.includes(group)) : undefined;
	const only = grouped?.length ? group : "";
	const listed = grouped?.length ? grouped : data.stickers;
	const counts = { pending: 0, approved: 0, rejected: 0 };
	for (const { status } of listed) counts[status]++;
	const tab = picked ?? (counts.pending > 0 ? "pending" : "approved");
	// 默认状态只在进入分组时决定；删完最后一张待审核的表情不要自动切到另一个状态。
	if (picked === null && (!group || only)) setPicked(tab);
	const shown: Sticker[] = [];
	let selected: Sticker | undefined;
	for (const s of listed) {
		if (s.status !== tab) continue;
		if (s.id === chosen) selected = s;
		if (shown.length < limit) shown.push(s);
		if (shown.length === limit && (!chosen || selected)) break;
	}
	const sticker = selected ?? shown[0];
	/** 所在的组都停用了 */
	const unused = (s: Sticker) => s.groups.length > 0 && s.groups.every((id) => off.includes(id));
	const upload = async (list: File[]) => {
		let added = 0;
		for (const [i, file] of list.entries()) {
			setProgress(`${i + 1}/${list.length}`);
			try {
				if ((await api<{ created: boolean }>("POST", "stickers", file)).created) added++;
			} catch (error) {
				report(error);
			}
		}
		setProgress("");
		toast(added === list.length ? `已添加 ${added} 张` : `已添加 ${added} 张，其余重复或无法使用`);
		setPicked("pending");
		setChosen("");
		await refresh("stickers");
	};
	const importZip = async (list: File[]) => {
		let added = 0;
		let lastPack = "";
		for (const [i, file] of list.entries()) {
			setProgress(`${i + 1}/${list.length}`);
			try {
				const res = await api<{ pack: LocalStickerPack; added: number }>(
					"POST",
					`sticker-packs?name=${encodeURIComponent(file.name)}`,
					file,
				);
				added += res.added;
				lastPack = res.pack.id;
			} catch (error) {
				report(error);
			}
		}
		setProgress("");
		if (added > 0) {
			toast(`已导入 ${added} 张表情`);
			showGroup(lastPack);
		}
		await refresh("stickers");
	};
	/** 图片和压缩包可以一起选 */
	const take = async (files: File[]) => {
		const [zips = [], images = []] = [true, false].map((zip) => files.filter((f) => /\.zip$/i.test(f.name) === zip));
		if (images.length > 0) await upload(images);
		if (zips.length > 0) await importZip(zips);
	};
	const showGroup = (id: string) => {
		setGroup(id);
		setPicked(null);
		setChosen("");
		setLimit(PAGE);
	};
	const tools = (
		<div className="@container">
			<div className="grid min-w-0 items-center gap-2 @2xl:grid-cols-[minmax(0,1fr)_auto]">
				<Seg
					label="状态"
					className="min-w-0 max-sm:auto-cols-fr max-sm:[&_button]:px-1.5 max-sm:[&_button]:text-sm/4 max-sm:[&_button]:whitespace-normal"
					value={tab}
					items={tabs().map(([id, label]) => [id, `${label} ${counts[id]}`])}
					onChange={(next) => {
						if (next === tab) return;
						setPicked(next);
						setChosen("");
						setLimit(PAGE);
					}}
				/>
				<div className="flex min-w-0 items-center justify-between gap-2">
					<GroupTools data={data} only={only} onOnly={showGroup} foot={foot}>
						{children}
					</GroupTools>
					<div className="relative">
						<FileButton
							kind="primary"
							className={cn("min-w-16 px-3 max-sm:px-2 max-sm:text-base", progress && "data-[state=busy]:[&>.spinner]:hidden")}
							multiple
							accept="image/png,image/jpeg,image/webp,image/gif,.zip,application/zip"
							onFiles={take}
						>
							上传
						</FileButton>
						<span role="status" className="pointer-events-none absolute inset-0 grid place-items-center font-cute text-sm">
							{progress && (
								<>
									<span className="sr-only">正在处理 {progress}</span>
									<span aria-hidden="true">{progress}</span>
								</>
							)}
						</span>
					</div>
				</div>
			</div>
		</div>
	);
	const results = (
		<div className="flex flex-col gap-5">
			{shown.length === 0 ? (
				<Empty>{data.stickers.length === 0 ? "上传几张，或者添加在线套组的链接。" : "这里没有表情。"}</Empty>
			) : (
				<ul className="grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-3.5 pt-2">
					{shown.map((s, i) => (
						<li key={s.id}>
							<button
								type="button"
								aria-pressed={s === sticker}
								onClick={() => setChosen(s.id)}
								className={cn(
									"flex h-37 w-full flex-col items-center justify-between rounded-[28px] px-3 pt-4 pb-3",
									pickTone(toneAt(i), s === sticker),
								)}
							>
								<img
									src={`../v1/stickers/${s.id}`}
									alt=""
									loading="lazy"
									className={cn("wiggle size-22 object-contain", unused(s) && "opacity-40")}
								/>
								<span className="max-w-full truncate text-sm">{nameOf(s)}</span>
							</button>
						</li>
					))}
				</ul>
			)}
			{counts[tab] > limit && (
				<Button className="self-center" onClick={() => setLimit(limit + PAGE)}>
					再显示 {Math.min(PAGE, counts[tab] - limit)} 张
				</Button>
			)}
		</div>
	);
	return (
		<Columns className="lg:grid-cols-[minmax(0,1fr)_21rem] 2xl:grid-cols-[minmax(0,1fr)_26rem]">
			<Column className="gap-5 [overflow-anchor:none]" pin={tools}>
				{wide ? (
					results
				) : (
					<Scroll className="h-[60svh]" tabIndex={0} role="region" aria-label="表情包">
						{results}
					</Scroll>
				)}
				<div className="mt-auto">
					<Collect settings={data.settings} />
				</div>
			</Column>
			{(wide || sticker) && (
				<Detail
					title={sticker ? nameOf(sticker) : "表情包"}
					view={sticker?.id ?? ""}
					open={sticker?.id === chosen}
					onClose={() => setChosen("")}
				>
					{sticker ? (
						<Editor key={sticker.id} value={sticker} canAnalyze={data.can_analyze} onDone={() => setChosen("")} />
					) : (
						<Empty>这里没有表情。</Empty>
					)}
				</Detail>
			)}
		</Columns>
	);
}
