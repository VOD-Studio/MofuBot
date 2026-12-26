import { useState } from "react";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { refresh, useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { FileButton } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Tag } from "#admin/shared/ui/display.tsx";
import { report, toast } from "#admin/shared/ui/feedback.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Detail, Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { versionsOf } from "../lib/versions.ts";
import type { Song } from "../model/types.ts";
import { CoverQueue } from "./Covers.tsx";
import { Editor } from "./Editor.tsx";
import { MakeCover } from "./MakeCover.tsx";

/** 与服务端的上限一致，先在这里拦下，不白传一遍 */
const MAX_SIZE = 10 << 20;

/** 可以选的人设，键是编号 */
function usePersonas() {
	const { personas, default: own, presets } = useData<PersonaLibrary>("personas");
	return new Map([own, ...personas, ...presets].map((p) => [p.id, p.name]));
}

/** 管理员上传的歌曲成品，点到时直接发 */
export function SongsPage() {
	const { songs } = useData<{ songs: Song[] }>("songs");
	const personas = usePersonas();
	const [chosen, setChosen] = useState("");
	const [progress, setProgress] = useState("");
	const song = songs.find((s) => s.id === chosen) ?? songs[0];
	const upload = async (list: File[]) => {
		let added = 0;
		let last = "";
		for (const [i, file] of list.entries()) {
			setProgress(`${i + 1}/${list.length}`);
			try {
				if (file.size > MAX_SIZE) throw new Error(`${file.name} 超过 10 MB，WAV 可以先转成 MP3`);
				const result = await api<{ song: Song; created: boolean }>("POST", `songs?name=${encodeURIComponent(file.name)}`, file);
				if (result.created) added++;
				last = result.song.id;
			} catch (error) {
				report(error);
			}
		}
		setProgress("");
		if (last) toast(added === list.length ? `已添加 ${added} 首` : `已添加 ${added} 首，其余重复或无法使用`);
		await refresh();
		// 只传一首时接着填说明
		if (list.length === 1 && last) setChosen(last);
	};
	return (
		<Page
			title="歌单"
			badge={progress && <Hint>正在处理 {progress}</Hint>}
			actions={
				<>
					<MakeCover versions={versionsOf(songs)} />
					<FileButton kind="primary" icon="upload" multiple accept=".mp3,.wav,audio/mpeg,audio/wav" onFiles={upload}>
						上传成品
					</FileButton>
				</>
			}
		>
			<Columns className={cn(song && "lg:grid-cols-[minmax(0,1fr)_21rem] 2xl:grid-cols-[minmax(0,1fr)_26rem]")}>
				<Column className="gap-5">
					<Hint>
						有人点到这里的歌时，直接把文件作为语音发出去，伴奏和唱法都是原来的，不花钱。点了这里没有的歌时，网站有原曲就去录一段放进来，没有就现编一首。
					</Hint>
					<CoverQueue personas={personas} />
					{songs.length === 0 ? (
						<Empty title="还没有歌">
							接上翻唱服务后，点“做翻唱”选一首原曲，就会用人设的声音唱出来。也可以上传做好的成品，MP3 或 WAV，每首最大 10
							MB。文件名写成“晴天（抖音版）.mp3”，歌名和版本会自动填好。
						</Empty>
					) : (
						<List label="歌曲">
							{songs.map((s) => (
								<Item
									key={s.id}
									media={<Icon name="song" size={38} className={cn(!s.enabled && "opacity-40")} />}
									title={s.title}
									hint={`${s.persona ? (personas.get(s.persona) ?? "已经删除的人设") : "谁都能唱"}，${s.uses > 0 ? `唱过 ${s.uses} 次` : "还没唱过"}`}
									end={
										<span className="flex shrink-0 gap-1.5">
											{!s.enabled && <Tag>已停用</Tag>}
											{s.version && (
												<Tag tone="lemon" className="max-w-28">
													<span className="truncate">{s.version}</span>
												</Tag>
											)}
										</span>
									}
									selected={s === song}
									onClick={() => setChosen(s.id)}
								/>
							))}
						</List>
					)}
				</Column>
				{song && (
					<Detail title={song.title} open={song.id === chosen} onClose={() => setChosen("")}>
						<Editor key={song.id} value={song} songs={songs} personas={personas} onDone={() => setChosen("")} />
					</Detail>
				)}
			</Columns>
		</Page>
	);
}
