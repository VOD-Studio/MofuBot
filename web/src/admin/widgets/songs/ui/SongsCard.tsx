import { useState } from "react";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { refresh, useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { FileButton } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { report, toast } from "#admin/shared/ui/feedback.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Item, List } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { versionsOf } from "../lib/versions.ts";
import type { Song } from "../model/types.ts";
import { CoverQueue } from "./Covers.tsx";
import { Editor } from "./Editor.tsx";
import { MakeCover } from "./MakeCover.tsx";

/** 与服务端的上限一致，先在这里拦下，不白传一遍 */
const MAX_SIZE = 10 << 20;

/** 可以选的机器人，键是编号 */
function usePersonas() {
	const { personas, default: own, presets } = useData<PersonaLibrary>("personas");
	return new Map([own, ...personas, ...presets].map((p) => [p.id, p.name]));
}

/** 一个机器人会唱的歌：用它的声音唱的，和谁都能唱的。点到时直接发成品 */
export function SongsCard({ robot }: { robot: string }) {
	const { songs } = useData<{ songs: Song[] }>("songs");
	const personas = usePersonas();
	const [chosen, setChosen] = useState("");
	const [progress, setProgress] = useState("");
	// 声音的主人已经删掉的歌没有别处可看，也列在这里
	const own = songs.filter((s) => !s.persona || s.persona === robot || !personas.has(s.persona));
	const song = songs.find((s) => s.id === chosen);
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
		await refresh("songs");
		// 只传一首时接着填说明
		if (list.length === 1 && last) setChosen(last);
	};
	return (
		<Card
			tone="off"
			title="会唱的歌"
			tape
			actions={
				<>
					<MakeCover robot={robot} versions={versionsOf(songs)} />
					<FileButton icon="upload" multiple accept=".mp3,.wav,audio/mpeg,audio/wav" onFiles={upload}>
						上传成品
					</FileButton>
				</>
			}
		>
			<Hint>
				有人点到这里的歌时，直接把文件作为语音发出去，不花钱。点了这里没有的，网站有原曲就去录一段放进来，没有就现编一首。
			</Hint>
			{progress && <Hint>正在处理 {progress}</Hint>}
			<CoverQueue personas={personas} />
			{own.length === 0 ? (
				<Hint>
					还没有歌。接上翻唱服务后，点“做翻唱”选一首原曲，就会用它的声音唱出来。也可以上传做好的成品，MP3 或 WAV，每首最大 10
					MB；文件名写成“晴天（抖音版）.mp3”，歌名和版本会自动填好。
				</Hint>
			) : (
				<List label="歌曲" className="-mx-2">
					{own.map((s) => (
						<Item
							key={s.id}
							media={<Icon name="song" size={38} className={cn(!s.enabled && "opacity-40")} />}
							title={s.title}
							hint={`${!s.persona ? "谁都能唱" : s.persona === robot ? "只有它唱" : "唱的机器人已经删除"}，${s.uses > 0 ? `唱过 ${s.uses} 次` : "还没唱过"}`}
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
			{own.length < songs.length && <Hint>别的机器人还会唱 {songs.length - own.length} 首，在它们那里看。</Hint>}
			{song && (
				<Dialog title={song.title} onClose={() => setChosen("")}>
					<Editor key={song.id} value={song} songs={songs} personas={personas} onDone={() => setChosen("")} />
				</Dialog>
			)}
		</Card>
	);
}
