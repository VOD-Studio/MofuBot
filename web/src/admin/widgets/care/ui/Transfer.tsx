import { useState } from "react";
import { type Site, siteName } from "#admin/entities/site/model/types.ts";
import { api, download } from "#admin/shared/api/client.ts";
import { reset, useData } from "#admin/shared/api/query.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Check, Field } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { date, number } from "#common/format.ts";

interface Report {
	site: string;
	exported_at: string;
	counts: { kind: string; added: number; existing: number }[];
}

const KINDS: Record<string, string> = {
	personas: "机器人",
	settings: "网站设置",
	rooms: "聊天室和学到的说法",
	memories: "记忆",
	conversations: "对话和提醒",
	stickers: "自己上传的表情",
	songs: "歌单",
	voices: "音色",
	documents: "补充资料",
};

/** 把一个网站搬到另一套部署，或把两边的数据合到一起 */
export function Transfer() {
	const { sites } = useData<{ sites: Site[] }>("sites");
	const [chosen, setChosen] = useState("");
	const [pending, setPending] = useState<{ file: File; report: Report } | null>(null);
	const site = sites.find((s) => s.id === chosen) ?? sites[0];
	const base = `sites/${site?.id}`;
	return (
		<Card
			tone="lilac"
			tape
			title="把数据搬到别的服务器"
			hint="机器人、声音、记忆、表情和歌单会一起带走，密钥不会。"
			actions={
				site && (
					<>
						<Button kind="primary" onClick={() => download(`${base}/export`)}>
							导出
						</Button>
						<FileButton
							accept=".gz"
							onFiles={async ([file]) => {
								if (file) setPending({ file, report: await api<Report>("POST", `${base}/import`, file) });
							}}
						>
							导入
						</FileButton>
					</>
				)
			}
		>
			{sites.length > 1 && (
				<Field label="哪个网站" help="一次搬一个网站的数据。">
					<Choice
						value={site?.id ?? ""}
						onChange={(id) => {
							setChosen(id);
							setPending(null);
						}}
						options={sites.map((s) => ({ value: s.id, label: siteName(s) }))}
					/>
				</Field>
			)}
			{pending && <Preview key={pending.file.name} base={base} {...pending} onClose={() => setPending(null)} />}
			<Hint>
				{site
					? "导入前先列出每类会新增多少。两边都有的留下现在的，重复导入不会多出来。里面有用户的对话和记忆，请妥善保管。"
					: "还没有网站，先在“渠道”里加一个。"}
			</Hint>
		</Card>
	);
}

function Preview({ base, file, report, onClose }: { base: string; file: File; report: Report; onClose: () => void }) {
	// 设置会整个换掉，默认不动现在的
	const [skipped, setSkipped] = useState(["settings"]);
	const chosen = report.counts.filter((c) => !skipped.includes(c.kind)).map((c) => c.kind);
	if (report.counts.length === 0) return <p>里面没有可以导入的内容。</p>;
	return (
		<>
			<p>
				这份是“{report.site}”的，导出于 {date(report.exported_at)}。
			</p>
			<ul className="grid grid-cols-[repeat(auto-fit,minmax(min(17rem,100%),1fr))] gap-2.5">
				{report.counts.map(({ kind, added, existing }) => (
					<li key={kind} className="flex items-center gap-2 rounded-3xl bg-paper px-4 py-1">
						<div className="min-w-0 flex-1">
							<Check
								label={KINDS[kind] ?? kind}
								note={kind === "settings" ? "会换掉现在的设置" : existing > 0 ? `已经有 ${number(existing)}` : undefined}
								value={!skipped.includes(kind)}
								onChange={(on) => setSkipped(on ? skipped.filter((k) => k !== kind) : [...skipped, kind])}
							/>
						</div>
						{kind !== "settings" && (
							<Tag tone={added > 0 ? "mint" : "lilac"}>{added > 0 ? `新增 ${number(added)}` : "已经有"}</Tag>
						)}
					</li>
				))}
			</ul>
			<div className="flex flex-wrap justify-end gap-2.5">
				<Button onClick={onClose}>取消</Button>
				<Button
					kind="primary"
					disabled={chosen.length === 0}
					onClick={async () => {
						await api("POST", `${base}/import?apply=1&kinds=${chosen.join(",")}`, file);
						await reset();
						toast("已经导入");
						onClose();
					}}
				>
					导入选中的
				</Button>
			</div>
		</>
	);
}
