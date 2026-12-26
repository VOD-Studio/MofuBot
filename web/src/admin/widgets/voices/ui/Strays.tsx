import { useQuery } from "@tanstack/react-query";
import type { ProviderKey } from "#admin/entities/model/model/types.ts";
import { spread } from "#admin/entities/voice/api/spread.ts";
import type { OwnVoice, StrayVoice } from "#admin/entities/voice/model/types.ts";
import { Gender } from "#admin/features/voice-create/ui/Gender.tsx";
import { api } from "#admin/shared/api/client.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Problem } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";

export const account = (source: string, key: ProviderKey) => (key.tail ? `${source} …${key.tail}` : source);

/** 账号里已有的音色。收进来以后，别的账号也能用 */
export function Strays({ onDone }: { onDone: (id: string) => void }) {
	const { data, error } = useQuery({
		queryKey: ["voices/strays"],
		queryFn: () => api<{ voices: StrayVoice[] }>("GET", "voices/strays"),
		staleTime: 60_000,
		meta: { quiet: true },
	});
	if (error) return <Problem>没有读到账号里的音色：{served(error.message)}</Problem>;
	if (!data?.voices.length) return null;
	return (
		<Card tone="lilac" title="只在一个账号里的音色" hint="以前在服务商网站上做的。收进来以后会保存它的录音，并同步到其他账号。">
			<ul className="flex flex-col gap-2.5">
				{data.voices.map((v) => (
					<Strip
						key={v.id}
						tone="paper"
						title={
							<span className="flex flex-wrap items-center gap-2">
								{v.name || v.id}
								<Gender value={v.gender} />
							</span>
						}
						hint={account(v.source, v.key)}
						actions={
							<Button
								onClick={async () => {
									const voice = await api<OwnVoice>("POST", `voices/strays/${encodeURIComponent(v.id)}`);
									const failed = await spread(voice);
									if (failed) toast(`已收进来，还有 ${failed} 个账号没有同步成功`);
									onDone(voice.id);
								}}
							>
								收进来
							</Button>
						}
					/>
				))}
			</ul>
		</Card>
	);
}
