import { useState } from "react";
import type { Persona } from "#admin/entities/persona/model/types.ts";
import { spread } from "#admin/entities/voice/api/spread.ts";
import type { OwnVoice } from "#admin/entities/voice/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Area, Check, Field, Text } from "#admin/shared/ui/field.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { Voice } from "#admin/shared/ui/voice.tsx";
import { GENDERS } from "./Gender.tsx";

/** 与服务端的上限一致，先在这里拦下 */
const MAX_SIZE = 5 << 20;
export const LANGUAGES = [
	{ value: "zh", label: "中文" },
	{ value: "en", label: "英语" },
	{ value: "ja", label: "日语" },
	{ value: "ko", label: "韩语" },
	{ value: "fr", label: "法语" },
	{ value: "de", label: "德语" },
	{ value: "es", label: "西班牙语" },
	{ value: "pt", label: "葡萄牙语" },
	{ value: "it", label: "意大利语" },
	{ value: "ru", label: "俄语" },
];

type Sketch = { id: string; voice: string };

/** 做一个音色：先生成候选，听过再选。persona 用来预先填好描述和试听的话 */
export function MakeVoice({
	persona,
	onClose,
	onMade,
}: {
	persona?: Pick<Persona, "name" | "voice" | "greeting">;
	onClose: () => void;
	onMade: (voice: OwnVoice) => void;
}) {
	const [way, setWay] = useState<"clone" | "design">("clone");
	const [file, setFile] = useState<File | null>(null);
	const [denoise, setDenoise] = useState(false);
	const [language, setLanguage] = useState("zh");
	const [look, setLook] = useState(persona?.voice ?? "");
	const [line, setLine] = useState(persona?.greeting ?? "");
	const [sketches, setSketches] = useState<Sketch[]>([]);
	const [picked, setPicked] = useState("");
	const [about, setAbout] = useState({ name: persona?.name ?? "", gender: "", note: "" });
	const show = ({ drafts }: { drafts: Sketch[] }) => {
		setSketches(drafts);
		setPicked(drafts[0]?.id ?? "");
	};
	// 改了要求，之前的候选就不作数了
	const redo = () => show({ drafts: [] });
	const clone = async () => {
		const query = new URLSearchParams({ language, denoise: denoise ? "1" : "" });
		show(await api("POST", `voices/clones?${query}`, file));
	};
	const save = async () => {
		if (!picked) throw new Error("先生成候选，听过再保存");
		const voice = await api<OwnVoice>("POST", "voices", { ...about, draft: picked });
		const failed = await spread(voice);
		if (failed) toast(`已保存，还有 ${failed} 个账号没有同步成功`);
		onMade(voice);
	};
	return (
		<Dialog title="做一个音色" onClose={onClose} onSave={save}>
			<Seg
				label="做法"
				value={way}
				items={[
					["clone", "用录音复刻"],
					["design", "用文字描述"],
				]}
				onChange={(next) => {
					setWay(next);
					redo();
				}}
			/>
			{way === "clone" ? (
				<>
					<div className="flex flex-col gap-2">
						<div className="flex flex-wrap items-center gap-2.5">
							<FileButton
								icon="upload"
								accept="audio/*,.mp3,.wav,.m4a,.ogg,.webm"
								onFiles={async ([next]) => {
									if (!next) return;
									if (next.size > MAX_SIZE) throw new Error("录音最大 5 MB，可以剪短或转成 MP3");
									setFile(next);
									redo();
								}}
							>
								{file ? "换一段录音" : "选一段录音"}
							</FileButton>
							{file && <span className="wrap-anywhere min-w-0 text-sm">{file.name}</span>}
						</div>
						<Hint>一个人清楚地说话，至少 3 秒，没有音乐，最大 5 MB；只听前一分钟。请用本人的声音，或者得到对方同意。</Hint>
					</div>
					<Check
						label="去掉杂音"
						help="录音环境比较吵时打开。"
						value={denoise}
						onChange={(next) => {
							setDenoise(next);
							redo();
						}}
					/>
				</>
			) : (
				<>
					<Field label="想要的声音" help="写年纪、性别、音色和说话习惯，不用写一时的情绪。">
						<Area value={look} placeholder="比如：十七八岁的少女，声音清亮，语速偏快，尾音微微上扬" onChange={setLook} />
					</Field>
					<Field label="试听时说的话" help="写一句它平时会说的，留空时由对方决定。">
						<Area rows={2} value={line} onChange={setLine} />
					</Field>
				</>
			)}
			<Field label="说哪种语言">
				<Choice
					value={language}
					options={LANGUAGES}
					onChange={(next) => {
						setLanguage(next);
						redo();
					}}
				/>
			</Field>
			<div className="flex flex-col gap-2">
				{way === "clone" ? (
					<Button disabled={!file} onClick={clone}>
						{sketches.length > 0 ? "再复刻一次" : "复刻出来听听"}
					</Button>
				) : (
					<Button
						disabled={look.trim().length < 3}
						onClick={async () => show(await api("POST", "voices/designs", { look, line, language }))}
					>
						{sketches.length > 0 ? "再来三个" : "做三个听听"}
					</Button>
				)}
				<Hint>每次生成按试听那句话的字数收费，保存不另外收费；同步到其他账号时，每个账号各收一次。</Hint>
			</div>
			{sketches.length > 0 && (
				<>
					<ul className="flex flex-col gap-2.5" aria-label="候选">
						{sketches.map((s, i) => (
							<li key={s.id} className="flex flex-wrap items-center gap-2.5">
								<div className="min-w-0 flex-1">
									<Voice src={s.voice} />
								</div>
								{sketches.length > 1 && (
									<button
										type="button"
										aria-pressed={s.id === picked}
										aria-label={`选第 ${i + 1} 个`}
										onClick={() => setPicked(s.id)}
										className="min-h-11 rounded-2xl bg-field px-4 font-cute transition-colors aria-pressed:bg-lemon"
									>
										{s.id === picked ? "选中了" : "选它"}
									</button>
								)}
							</li>
						))}
					</ul>
					<Field label="名字">
						<Text required value={about.name} onChange={(name) => setAbout({ ...about, name })} />
					</Field>
					<Field label="性别">
						<Choice value={about.gender} options={GENDERS} onChange={(gender) => setAbout({ ...about, gender })} />
					</Field>
					<Field label="说明">
						<Text value={about.note} placeholder="比如：温柔，语速偏慢" onChange={(note) => setAbout({ ...about, note })} />
					</Field>
				</>
			)}
		</Dialog>
	);
}
