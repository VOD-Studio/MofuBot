import { useState } from "react";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { change, useData } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Choice, Combo } from "#admin/shared/ui/choice.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Field, Text } from "#admin/shared/ui/field.tsx";
import { Count } from "#admin/shared/ui/number.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { useCovers } from "../model/useCovers.ts";

/** 与服务端的上限一致 */
const MAX_SIZE = 20 << 20;
const CHORUS = 45;
const ORIGINALS = ".mp3,.wav,.flac,.ogg,audio/mpeg,audio/wav,audio/flac,audio/ogg";

/** 选一首原曲，用人设的声音翻唱 */
export function MakeCover({ robot, versions }: { robot: string; versions: string[] }) {
	const { trouble } = useCovers();
	const [file, setFile] = useState<File | null>(null);
	if (trouble)
		return (
			<Button icon="mic" onClick={() => toast(served(trouble))}>
				做翻唱
			</Button>
		);
	return (
		<>
			<FileButton
				icon="mic"
				accept={ORIGINALS}
				onFiles={async ([picked]) => {
					if (!picked) return;
					if (picked.size > MAX_SIZE) throw new Error(`${picked.name} 超过 20 MB，可以先转成 MP3`);
					setFile(picked);
				}}
			>
				做翻唱
			</FileButton>
			{file && <CoverDialog robot={robot} file={file} versions={versions} onClose={() => setFile(null)} />}
		</>
	);
}

type Part = "chorus" | "whole" | "own";

function CoverDialog({ robot, file, versions, onClose }: { robot: string; file: File; versions: string[]; onClose: () => void }) {
	const { personas, default: own, presets } = useData<PersonaLibrary>("personas");
	const [title, setTitle] = useState("");
	const [version, setVersion] = useState("");
	const [persona, setPersona] = useState(robot || own.id);
	const [part, setPart] = useState<Part>("chorus");
	const [start, setStart] = useState(0);
	const [seconds, setSeconds] = useState(CHORUS);
	return (
		<Dialog
			title="做翻唱"
			saveLabel="开始做"
			onClose={onClose}
			onSave={async () => {
				const query = new URLSearchParams({
					name: file.name,
					title,
					version,
					persona,
				});
				if (part !== "whole") query.set("seconds", String(part === "chorus" ? CHORUS : seconds));
				if (part === "own") query.set("start", String(start));
				await change("POST", `covers?${query}`, file);
				toast("已经排上，做好后会出现在歌单里");
			}}
		>
			<Hint>主唱换成它的声音，伴奏和唱法都是原曲的。请确认你有权使用这首歌。</Hint>
			<Field label="歌名" help={`不填就按文件名“${file.name}”来写。`}>
				<Text value={title} onChange={setTitle} />
			</Field>
			<Field label="版本">
				<Combo
					value={version}
					placeholder={part === "chorus" ? "副歌" : "比如：抖音版"}
					options={versions.map((v) => ({ value: v, label: v }))}
					onChange={setVersion}
				/>
			</Field>
			<Field label="用谁的声音唱">
				<Choice
					value={persona}
					options={[own, ...personas, ...presets].map((p) => ({ value: p.id, label: p.name }))}
					onChange={setPersona}
				/>
			</Field>
			<div className="flex flex-col gap-1.5">
				<Seg
					label="唱哪一段"
					value={part}
					onChange={setPart}
					items={[
						["chorus", "副歌"],
						["whole", "整首"],
						["own", "自己选"],
					]}
				/>
				<Hint>
					{part === "chorus"
						? "自动找出副歌，不到一分钟。没有显卡时要做几分钟。"
						: part === "whole"
							? "没有显卡时一首要做半小时左右，最长 8 分钟。"
							: "从指定的地方开始唱，最长 8 分钟。"}
				</Hint>
			</div>
			{/* 用不到时只变灰，切换时弹窗大小不变 */}
			<div inert={part !== "own"} className={cn("flex flex-col gap-4.5 transition-opacity", part !== "own" && "opacity-35")}>
				<Count label="从第几秒开始" value={start} step={5} unit="秒" onChange={setStart} />
				<Count label="唱多久" value={seconds} step={5} unit="秒" zero="到结尾" max={480} onChange={setSeconds} />
			</div>
		</Dialog>
	);
}
