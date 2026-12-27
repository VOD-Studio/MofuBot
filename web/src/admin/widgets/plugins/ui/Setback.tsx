import { Link } from "@tanstack/react-router";
import type { Offer, Plugin } from "#admin/entities/plugin/model/types.ts";
import { change } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { Glyph } from "#admin/shared/tree/glyph.tsx";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import type { Wanted } from "./Consent.tsx";

/** 新版没有启动成功、已经自动换回来的说明 */
export function Setback({
	plugin: { manifest, setback },
	offer,
	onInstall,
}: {
	plugin: Plugin;
	offer?: Offer;
	onInstall: (wanted: Wanted) => Promise<unknown>;
}) {
	if (!setback) return null;
	const { id, name, version } = manifest;
	const again = offer?.versions.find((r) => r.version === setback.version && !r.blocked);
	return (
		<section aria-label="换回来了" className="flex items-start gap-4 rounded-4xl bg-lemon p-5 [--field:var(--paper)]">
			<span className="grid size-11.5 shrink-0 place-items-center rounded-2xl bg-sun text-plum">
				<Glyph name="history" size={26} />
			</span>
			<div className="flex min-w-0 flex-1 flex-col gap-3">
				<div>
					<h2 className="wrap-anywhere font-cute text-[21px]/7">{`${name} 换回 ${version} 了`}</h2>
					<p className="wrap-anywhere">
						{`${setback.version} 启动失败：${served(setback.reason)}。升级前的数据也一起换回来了，没有丢。`}
					</p>
				</div>
				<div className="flex flex-wrap gap-2.5">
					<Link
						to="/plugins/$plugin/{-$tab}"
						params={{ plugin: id, tab: "logs" }}
						className="flex h-11 items-center rounded-2xl bg-paper px-4 font-cute text-lg"
					>
						看日志
					</Link>
					{again && <Button onClick={() => onInstall({ offer: offer as Offer, version: setback.version })}>再试一次</Button>}
				</div>
			</div>
			<Mini icon="close" label="知道了" onClick={() => change("DELETE", `plugins/${id}/setback`)} />
		</section>
	);
}
