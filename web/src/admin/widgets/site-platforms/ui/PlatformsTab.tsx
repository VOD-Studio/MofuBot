import { useState } from "react";
import { useData } from "#admin/shared/api/query.ts";
import { Mini } from "#admin/shared/ui/button.tsx";
import { Copyable } from "#admin/shared/ui/copy.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Empty, Hint, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { blank, type Doing, iconOf } from "../lib/platform.ts";
import type { Platform, PlatformKind, Platforms } from "../model/types.ts";
import { EditDialog } from "./EditDialog.tsx";
import { ScanDialog } from "./ScanDialog.tsx";

const STATES = {
	off: { tone: "off", label: "已停用" },
	connecting: { tone: "lemon", label: "连接中" },
	online: { tone: "mint", label: "已连接" },
	error: { tone: "pink", label: "没连上" },
} as const;

export function PlatformsTab({ base }: { base: string }) {
	const { kinds, platforms } = useData<Platforms>(`${base}/platforms`, ({ platforms }) =>
		platforms.some((p) => p.status.state === "connecting") ? 2000 : 10_000,
	);
	const [doing, setDoing] = useState<Doing | null>(null);
	const close = () => setDoing(null);
	const add = (kind: PlatformKind) => setDoing(kind.scan ? { type: "scan", kind } : { type: "edit", kind, value: blank(kind) });
	return (
		<>
			<Columns className="lg:grid-cols-[minmax(0,1fr)_22rem] 2xl:grid-cols-[minmax(0,1fr)_28rem]">
				<Column>
					{platforms.length === 0 ? (
						<Empty title="还只在网站上">选一个平台，它会用同一个人设在那里聊天。</Empty>
					) : (
						<ul aria-label="平台账号" className="flex flex-col gap-3">
							{platforms.map((p) => {
								const kind = kinds.find((k) => k.id === p.kind);
								const { tone, label } = STATES[p.status.state];
								if (!kind) return null;
								return (
									<Strip
										key={p.id}
										tone={tone}
										media={<Icon name={iconOf(p.kind)} size={50} className="-rotate-5" />}
										title={p.name}
										hint={[kind.label !== p.name && kind.label, p.status.name !== kind.label && p.status.name, whoCan(p, kind)]
											.filter(Boolean)
											.join(" · ")}
										actions={
											<>
												<Tag tone={tone === "off" ? "paper" : tone}>
													{p.status.state === "connecting" && kind.key ? "等程序来取" : label}
												</Tag>
												<Mini
													icon="edit"
													label={`设置 ${p.name}`}
													onClick={() => setDoing({ type: "edit", kind, value: p, existing: p })}
												/>
											</>
										}
									>
										{p.status.state === "error" && <Problem>{p.status.error}</Problem>}
									</Strip>
								);
							})}
						</ul>
					)}
				</Column>
				<Column>
					<Card dotted tape title="接到别的平台" hint="同一个平台可以接多个账号。">
						<ul className="flex flex-col gap-2">
							{kinds.map((k) => (
								<li key={k.id}>
									<button
										type="button"
										onClick={() => add(k)}
										className="group flex w-full items-center gap-3.5 rounded-3xl bg-paper px-3.5 py-2.5 text-left transition-colors hover:bg-lilac"
									>
										<Icon
											name={iconOf(k.id)}
											size={46}
											className="-rotate-5 transition-transform duration-300 ease-spring group-hover:rotate-5"
										/>
										<span className="min-w-0 flex-1">
											<span className="block font-cute text-lg/6.5">{k.label}</span>
											<span className="block text-mut text-sm">{k.help}</span>
										</span>
									</button>
								</li>
							))}
						</ul>
					</Card>
				</Column>
			</Columns>
			{doing?.type === "edit" && (
				<EditDialog
					key={doing.existing?.id}
					{...doing}
					base={base}
					onClose={close}
					onKey={(name, key) => setDoing({ type: "key", name, key })}
					onScan={() => setDoing({ type: "scan", kind: doing.kind, platform: doing.existing })}
				/>
			)}
			{doing?.type === "scan" && <ScanDialog base={base} platform={doing.platform} onClose={close} />}
			{doing?.type === "key" && (
				<Dialog title={doing.name} onClose={close}>
					<Hint>密钥只显示这一次。程序带着它向 /v1/platform/chat 转交消息，从 /v1/platform/events 领取要说的话。</Hint>
					<Copyable text={doing.key} label="复制密钥" />
				</Dialog>
			)}
		</>
	);
}

function whoCan(p: Platform, kind: PlatformKind) {
	const direct = { all: "谁都能私聊", linked: "绑定后能私聊", none: "不回私聊" }[p.direct];
	return kind.abilities.groups && !p.groups ? `${direct}，不进群` : direct;
}
