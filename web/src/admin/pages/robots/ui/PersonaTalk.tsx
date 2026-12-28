import { useState } from "react";
import type { Persona } from "#admin/entities/persona/model/types.ts";
import { type Site, siteName } from "#admin/entities/site/model/types.ts";
import { useRehearsal } from "#admin/features/rehearsal/model/useRehearsal.ts";
import { Feed, Said, Say, Typing } from "#admin/features/rehearsal/ui/Feed.tsx";
import { Button } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Empty } from "#admin/shared/ui/display.tsx";
import { Face } from "#admin/shared/ui/icon.tsx";

/** 和一个人设试聊，回复里能用到所选网站的内容 */
export function PersonaTalk({
	sites,
	persona,
	onCompare,
}: {
	sites: Site[];
	persona: Persona;
	onCompare: (site: string) => void;
}) {
	const [chosen, setChosen] = useState("");
	const site = sites.find((s) => s.id === chosen) ?? sites.find((s) => s.online) ?? sites[0];
	const { entries, busy, send } = useRehearsal({ site: site?.id ?? "", persona });
	const face = <Face src={persona.avatar} name={persona.name} className="size-9 border-2" />;
	return (
		<section
			aria-label="试聊"
			className="sheet-dots flex min-h-110 min-w-0 flex-col gap-2 rounded-[34px] p-3 max-lg:h-[60dvh] lg:max-xl:h-[calc(100dvh-10rem)] xl:grow xl:basis-0"
		>
			<div className="flex min-h-12 flex-wrap items-center gap-2 pl-2.5">
				<h2 className="min-w-0 grow truncate font-cute text-xl">和{persona.name || "它"}试聊</h2>
				{site && (
					<Button disabled={busy || !persona.name.trim()} onClick={() => onCompare(site.id)}>
						同题盲测
					</Button>
				)}
				{sites.length > 1 && (
					<div className="w-36 shrink-0">
						<Choice
							label="用哪个网站的内容"
							value={site?.id ?? ""}
							onChange={setChosen}
							options={sites.map((s) => ({ value: s.id, label: siteName(s) }))}
						/>
					</div>
				)}
			</div>
			{!site ? (
				<Empty>先接入一个网站，才能试聊。</Empty>
			) : (
				<>
					<Feed label="试聊内容" newest={entries.length + Number(busy)}>
						{persona.greeting && (
							<div className="flex items-end gap-2">
								{face}
								<Said texts={[persona.greeting]} />
							</div>
						)}
						{entries.map((v, i) =>
							v.self ? (
								<div key={i} className="flex items-end gap-2">
									{face}
									<Said {...v} />
								</div>
							) : (
								<p key={i} className="bubble mine pop ml-auto shrink-0">
									{v.text}
								</p>
							),
						)}
						{busy && <Typing>正在输入</Typing>}
					</Feed>
					<Say placeholder="说点什么" busy={busy} onSend={send} />
				</>
			)}
		</section>
	);
}
