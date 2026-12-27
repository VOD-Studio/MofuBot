import { Suspense, useState } from "react";
import { change, useData } from "#admin/shared/api/query.ts";
import { lines } from "#admin/shared/lib/lines.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint, Loading, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Area, Field } from "#admin/shared/ui/field.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Strip } from "#admin/shared/ui/list.tsx";
import { official, origin, trust } from "../lib/market.ts";
import type { Market, Offer, Plugin } from "../model/types.ts";

/** 挑选并安装插件 */
export function MarketDialog({ onClose, onInstalled }: { onClose: () => void; onInstalled: (id: string) => void }) {
	return (
		<Dialog title="插件市场" onClose={onClose}>
			<div className="flex min-h-96 flex-col gap-6">
				<Suspense fallback={<Loading rows={3} tall />}>
					<Shelf onInstalled={onInstalled} />
				</Suspense>
			</div>
		</Dialog>
	);
}

function Shelf({ onInstalled }: { onInstalled: (id: string) => void }) {
	const { sources, plugins } = useData<Market>("market");
	const [text, setText] = useState(() => lines.from(sources.map((s) => s.url)));
	const urls = lines.to(text).map((url) => url.trim());
	const install = async (o: Offer) => {
		const p = await change<Plugin>("POST", "market/install", { source: o.source, id: o.id });
		toast(`已安装 ${p.manifest.name} ${p.manifest.version}`);
		if (!o.installed) onInstalled(o.id);
	};
	return (
		<>
			<div className="flex flex-col items-start gap-3">
				<div className="w-full">
					<Field label="更多插件目录" help="每行一个 https 地址。插件由目录的作者负责，只填你信任的。">
						<Area rows={2} value={text} placeholder="https://example.com/plugins.json" onChange={setText} />
					</Field>
				</div>
				<div className="flex flex-wrap gap-2">
					<Button disabled={urls.includes(official)} onClick={() => setText(lines.from([...urls, official]))}>
						填入官方目录
					</Button>
					<Button kind="primary" onClick={() => change("PUT", "market/sources", { sources: urls })}>
						保存目录
					</Button>
				</div>
			</div>
			{sources.map((s) => s.error && <Problem key={s.url}>{`${origin(s.url)} 读不到：${s.error}`}</Problem>)}
			{plugins.length === 0 ? (
				<Hint>还没有可以安装的插件。</Hint>
			) : (
				<ul className="flex flex-col gap-2">
					{plugins.map((o) => (
						<Strip
							key={`${o.source} ${o.id}`}
							tone="lilac"
							media={<Die name={o.name} size={46} />}
							title={o.name}
							hint={
								<>
									{o.description}
									<span className="block text-mut text-xs">
										{[origin(o.source), o.author, o.version].filter(Boolean).join("，")}
										{o.homepage && (
											<>
												，
												<a href={o.homepage} target="_blank" rel="noreferrer" className="rounded-md underline underline-offset-4">
													主页
												</a>
											</>
										)}
									</span>
								</>
							}
							actions={
								o.installed && o.installed_from && o.installed_from !== o.source ? (
									<Button
										confirm={`已经装了同名的插件，来自${origin(o.installed_from)}。换成这一份会先停用，原来的配置和密钥会清空，保存的数据会留给它用。${o.source === "bundled" ? "" : trust()}`}
										onClick={() => install(o)}
									>
										换成这份
									</Button>
								) : o.installed === o.version ? (
									<Tag tone="mint">已安装</Tag>
								) : (
									<Button confirm={o.source === "bundled" ? undefined : trust()} onClick={() => install(o)}>
										{o.installed ? "更新" : "安装"}
									</Button>
								)
							}
						/>
					))}
				</ul>
			)}
		</>
	);
}
