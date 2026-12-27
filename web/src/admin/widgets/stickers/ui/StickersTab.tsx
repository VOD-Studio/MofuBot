import { type ReactNode, useRef, useState } from "react";
import type { LocalStickerPack, Sticker, StickerLibrary } from "#admin/entities/sticker/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { refresh, useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Empty, Hint } from "#admin/shared/ui/display.tsx";
import { report, toast } from "#admin/shared/ui/feedback.tsx";
import { Advanced } from "#admin/shared/ui/field.tsx";
import { Detail, HeadActions } from "#admin/shared/ui/page.tsx";
import { Column, Columns, Pinned, useWide } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { pickTone, toneAt } from "#admin/shared/ui/tone.ts";
import { nameOf, tabs } from "../lib/tabs.ts";
import { Editor } from "./Editor.tsx";
import { Collect, Groups } from "./Groups.tsx";

/** 每次多显示的张数，避免一次加载几百张动图 */
const PAGE = 60;

/** 表情库，所有机器人共用。children 是只属于这个机器人的设置，排在最前面，foot 是它的保存按钮 */
export function StickersTab({ children, foot }: { children: ReactNode; foot: ReactNode }) {
	const data = useData<StickerLibrary>("stickers", ({ kits }) => kits.some((k) => k.syncing) && 3000);
	const [limit, setLimit] = useState(PAGE);
	const [picked, setPicked] = useState<Sticker["status"] | null>(null);
	const [group, setGroup] = useState("");
	const [chosen, setChosen] = useState("");
	const [progress, setProgress] = useState("");
	const wide = useWide();
	const list = useRef<HTMLDivElement>(null);
	const { off } = data.settings;
	// 组被移除或清空后回到全部
	const only = data.stickers.some((s) => s.groups.includes(group)) ? group : "";
	const listed = only ? data.stickers.filter((s) => s.groups.includes(only)) : data.stickers;
	const count = (status: Sticker["status"]) => listed.filter((s) => s.status === status).length;
	const tab = picked ?? (count("pending") > 0 ? "pending" : "approved");
	const shown = listed.filter((s) => s.status === tab);
	const sticker = shown.find((s) => s.id === chosen) ?? shown[0];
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
		await refresh();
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
			if (lastPack) setGroup(lastPack);
			setPicked(null);
		}
		await refresh();
	};
	/** 图片和压缩包可以一起选 */
	const take = async (files: File[]) => {
		const [zips = [], images = []] = [true, false].map((zip) => files.filter((f) => /\.zip$/i.test(f.name) === zip));
		if (images.length > 0) await upload(images);
		if (zips.length > 0) await importZip(zips);
	};
	const status = (
		<Seg
			label="状态"
			className="self-start"
			value={tab}
			items={tabs().map(([id, label]) => [id, `${label} ${count(id)}`])}
			onChange={(next) => {
				setPicked(next);
				setLimit(PAGE);
				// 分组排在前面，不滚过去看不到换了什么
				requestAnimationFrame(() => list.current?.scrollIntoView());
			}}
		/>
	);
	return (
		<Columns className="lg:grid-cols-[minmax(0,1fr)_21rem] 2xl:grid-cols-[minmax(0,1fr)_26rem]">
			<Column className="gap-5" tools={wide && status}>
				<HeadActions>
					<FileButton
						kind="primary"
						multiple
						accept="image/png,image/jpeg,image/webp,image/gif,.zip,application/zip"
						onFiles={take}
					>
						上传
					</FileButton>
				</HeadActions>
				{progress && <Hint>正在处理 {progress}</Hint>}
				<Advanced title="分组和套组">
					{children}
					<Groups
						data={data}
						only={only}
						onOnly={(id) => {
							setGroup(id);
							setPicked(null);
							setLimit(PAGE);
						}}
					/>
				</Advanced>
				{!wide && <Pinned>{status}</Pinned>}
				<div ref={list} className="scroll-mt-20 lg:scroll-mt-2">
					{shown.length === 0 && (
						<Empty>{data.stickers.length === 0 ? "上传几张，或者添加在线套组的链接。" : "这里没有表情。"}</Empty>
					)}
					<ul className="grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-3.5 pt-2">
						{shown.slice(0, limit).map((s, i) => (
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
				</div>
				{shown.length > limit && (
					<Button className="self-center" onClick={() => setLimit(limit + PAGE)}>
						再显示 {Math.min(PAGE, shown.length - limit)} 张
					</Button>
				)}
				<div className="mt-auto">
					<Collect settings={data.settings} />
				</div>
				{foot}
			</Column>
			{sticker && (
				<Detail title={nameOf(sticker)} view={sticker.id} open={sticker.id === chosen} onClose={() => setChosen("")}>
					<Editor key={sticker.id} value={sticker} canAnalyze={data.can_analyze} onDone={() => setChosen("")} />
				</Detail>
			)}
		</Columns>
	);
}
