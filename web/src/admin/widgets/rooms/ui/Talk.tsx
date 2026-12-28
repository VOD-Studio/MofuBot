import type { ChatRoom, Site } from "#admin/entities/site/model/types.ts";
import { useRehearsal } from "#admin/features/rehearsal/model/useRehearsal.ts";
import { Feed, Said, Say, Typing } from "#admin/features/rehearsal/ui/Feed.tsx";
import { useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Empty, Hint } from "#admin/shared/ui/display.tsx";
import { Die, Tape } from "#admin/shared/ui/icon.tsx";
import type { Observation } from "../model/types.ts";

type Message = Observation["messages"][number] & { why?: string };

function reasonText(look: Observation["looks"][number]) {
	const from =
		look.source && look.source !== "llm" && look.source !== "host" ? look.source : look.reasons?.map((r) => r.plugin).join("、");
	return from ? `${look.why}（来源：${from}）` : look.why;
}

/** 把每次“看一眼”的理由放到对应的消息旁边：开口的写在它说的话下面，没开口的写在当时最后一条消息之后 */
function timeline({ messages, looks }: Observation) {
	const list: Message[] = messages.map((m) => ({ ...m }));
	const silent = new Map<string, string>();
	for (const look of looks) {
		const at = Date.parse(look.at);
		const text = reasonText(look);
		if (look.spoke) {
			const said = list.find((m) => m.self && !m.why && Date.parse(m.at) >= at - 2000);
			if (said) said.why = text;
			continue;
		}
		const before = list.findLast((m) => Date.parse(m.at) <= at);
		if (before) silent.set(before.id, text);
	}
	return { list, silent };
}

export function Talk({ base, site, room }: { base: string; site: Site; room: ChatRoom }) {
	const seen = useData<Observation>(`${base}/observation?room=${encodeURIComponent(room.id)}`, () => 5000);
	const { entries, busy, send, clear } = useRehearsal({ site: site.id, room: room.id });
	const { list, silent } = timeline(seen);
	return (
		<section
			aria-label="最近的对话"
			className="sheet-dots relative flex min-h-110 min-w-0 flex-col gap-2 rounded-[34px] p-3 max-lg:h-[60dvh] lg:max-xl:h-[calc(100dvh-19rem)] xl:grow xl:basis-0"
		>
			<Tape width={116} left="calc(50% - 58px)" />
			{seen.private ? (
				<div className="grid flex-1 place-items-center">
					<Empty title="这是私聊">内容只属于对方，这里不显示。</Empty>
				</div>
			) : (
				<>
					<Feed label="最近的对话" newest={`${list.at(-1)?.id} ${seen.looks.length} ${entries.length} ${busy}`}>
						{list.length === 0 && <Hint>还没有保存过对话。</Hint>}
						{list.map((m, i) => (
							<div key={m.id} className="flex flex-col gap-3.5">
								{m.self ? (
									<Said mine texts={[m.text || m.images || (m.files ? `（文件）${m.files}` : "（发了图片）")]} why={m.why} />
								) : (
									<div className="flex min-w-0 gap-2.5 pr-8">
										<Die name={m.name} round size={38} className={cn(list[i - 1]?.name === m.name && "invisible")} />
										<div className="min-w-0">
											{list[i - 1]?.name !== m.name && <p className="text-[13px] text-mut">{m.name}</p>}
											<p className="bubble">{m.text || (m.files ? `（文件）${m.files}` : `（图片）${m.images}`)}</p>
										</div>
									</div>
								)}
								{silent.has(m.id) && <p className="pl-12 text-right text-mut text-sm">没接话：{silent.get(m.id)}</p>}
							</div>
						))}
						{seen.thinking && <Typing>它在想要不要接话</Typing>}
						{entries.length > 0 && (
							<div className="flex items-center gap-3 text-mut text-sm">
								<hr className="flex-1 border-mut/30 border-dashed" />
								以下是试的，不会发到群里
								<button type="button" onClick={clear} className="rounded-lg px-1.5 underline underline-offset-4">
									清掉
								</button>
								<hr className="flex-1 border-mut/30 border-dashed" />
							</div>
						)}
						{entries.map((v, i) =>
							v.self ? (
								<Said key={i} mine {...v} why={v.silent ? `没接话：${v.why}` : v.why} />
							) : (
								<div key={i} className="pop flex min-w-0 gap-2.5 pr-8">
									<Die name="我" round size={38} />
									<p className="bubble">{v.text}</p>
								</div>
							),
						)}
						{busy && <Typing>它在想要不要接话</Typing>}
					</Feed>
					<Say placeholder="试着说一句，看它接不接" busy={busy} onSend={send} />
				</>
			)}
		</section>
	);
}
