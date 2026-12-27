import { Link } from "@tanstack/react-router";
import { type ReactNode, useState } from "react";
import type { ModelConfig } from "#admin/entities/model/model/types.ts";
import { personaOf } from "#admin/entities/persona/lib/library.ts";
import { RobotPicker } from "#admin/entities/persona/ui/RobotPicker.tsx";
import { assign } from "#admin/entities/place/api/assign.ts";
import { usePlaces } from "#admin/entities/place/model/usePlaces.ts";
import { iconOf } from "#admin/entities/platform/lib/platform.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { report } from "#admin/shared/ui/feedback.tsx";
import { Face, Icon, type IconName, Tape } from "#admin/shared/ui/icon.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { TONES, type Tone } from "#admin/shared/ui/tone.ts";
import { useDetect } from "#admin/widgets/models/model/useDetect.ts";
import { AddSource } from "#admin/widgets/models/ui/AddSource.tsx";

/** 第一次使用时要做的三件事，做完一步就保存一步 */
export function Start({ data, onSkip }: { data: ModelConfig; onSkip: () => void }) {
	const { places, kinds, library } = usePlaces();
	const [detecting, detect] = useDetect();
	const [picked, setPicked] = useState(library.default.id);
	// 只有一个地方时，在这里换人就是换那个地方的
	const place = places[0];
	const robot = place?.robot ?? personaOf(library, picked);
	const ready = (data.routes.chat ?? []).length > 0;
	return (
		<Page title={`三步，让${robot.name}上班`}>
			<Hint>顺序随意，做完一步就保存一步，之后都能改。</Hint>
			<ol className="grid grid-cols-1 gap-5 xl:grid-cols-3">
				<Step at={1} tone="sky" tape title="接上模型" hint="粘贴一个密钥，对话、看图和语音各用哪个会自动选好。" done={ready}>
					<AddSource bare data={data} onAdded={(id) => detect([id]).catch(report)} />
					<p role="status" className="text-sm">
						{detecting ? "正在逐个试用模型，可能要一两分钟" : ready ? "已经能说话了，还可以再加一个。" : ""}
					</p>
				</Step>
				<Step at={2} tone="peach" title="谁来上班" hint="每个机器人有自己的性格、声音和记忆，以后可以再加。">
					<RobotPicker
						library={library}
						value={robot.id}
						onPick={place ? (id) => assign(place, id) : setPicked}
						shown={4}
						className="grid-cols-2"
					/>
				</Step>
				<Step at={3} tone="mint" title="去哪里" hint="先选一个地方，以后可以再加。" done={places.length > 0}>
					<ul className="flex flex-col gap-2.5">
						<Way kind="site" icon="site" label="网站" robot={robot.id}>
							放一行代码
						</Way>
						{kinds.map((k) => (
							<Way key={k.id} kind={k.id} icon={iconOf(k.id)} label={k.label} robot={robot.id}>
								{k.brief}
							</Way>
						))}
					</ul>
				</Step>
			</ol>
			<div className="sheet-dots flex flex-wrap items-center gap-4 rounded-4xl p-4.5">
				<Face src={robot.avatar} name={robot.name} className="size-15" />
				<p className="bubble min-w-0 flex-1 basis-60">{robot.greeting || `你好呀，我是${robot.name}。`}</p>
				<Button onClick={onSkip}>先看看后台</Button>
			</div>
		</Page>
	);
}

const Step = ({
	at,
	tone,
	tape,
	title,
	hint,
	done,
	children,
}: {
	at: number;
	tone: Tone;
	tape?: boolean;
	title: string;
	hint: string;
	done?: boolean;
	children: ReactNode;
}) => (
	<li className={cn("relative flex min-w-0 flex-col gap-4 rounded-4xl p-5 [--field:var(--paper)] sm:p-6.5", TONES[tone])}>
		{tape && <Tape left="calc(50% - 48px)" />}
		<div>
			<span className="flex h-12 items-center font-cute text-[46px]/none text-accent">
				{done ? <Icon name="check" size={42} /> : at}
			</span>
			<h2 className="mt-2 font-cute text-2xl/8.5">{title}</h2>
			<p className="text-mut">{hint}</p>
		</div>
		{children}
	</li>
);

const Way = ({
	kind,
	icon,
	label,
	robot,
	children,
}: {
	kind: string;
	icon: IconName;
	label: string;
	robot: string;
	children: ReactNode;
}) => (
	<li>
		<Link
			to="/channels/new/{-$kind}"
			params={{ kind }}
			search={{ robot }}
			className="flex min-h-15.5 items-center gap-3.5 rounded-3xl bg-paper px-4 py-2 transition-transform duration-300 ease-spring hover:-translate-y-0.5"
		>
			<Icon name={icon} size={36} className="wiggle" />
			<span className="min-w-0 flex-1">
				<span className="block font-cute text-lg/6">{label}</span>
				<span className="block truncate text-mut text-sm">{children}</span>
			</span>
			<Icon name="next" size={20} />
		</Link>
	</li>
);
