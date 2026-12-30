import { useState } from "react";
import type { ServiceStatus } from "#admin/entities/service/model/types.ts";
import { download } from "#admin/shared/api/client.ts";
import { refresh, useData } from "#admin/shared/api/query.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { date, elapsed, size } from "#common/format.ts";
import { Transfer } from "./Transfer.tsx";
import { Updates } from "./Updates.tsx";

const Fact = ({ label, value, className }: { label: string; value: string; className: string }) => (
	<div className={`flex min-h-14.5 items-center justify-between gap-3 rounded-3xl px-5 ${className}`}>
		<dt className="shrink-0">{label}</dt>
		<dd className="wrap-anywhere text-right font-cute text-xl">{value}</dd>
	</div>
);

export function CareTab() {
	const status = useData<ServiceStatus>("status");
	const [packed, setPacked] = useState<number | null>(null);
	return (
		<Columns className="lg:grid-cols-[24rem_minmax(0,1fr)]">
			<Column className="gap-3.5">
				<Card
					tone="mint"
					tape
					icon="toolbox"
					title="备份"
					hint={status.backup_at ? `上次是 ${date(status.backup_at)}` : "还没有备份过"}
				>
					<p className="text-sm">网站、对话、记忆、机器人、设置和插件都在里面。加密密钥不在，要另外存一份。</p>
					{packed !== null && (
						<div>
							<div className="h-4 overflow-hidden rounded-full bg-paper">
								<span className="striped packing block h-full rounded-full" />
							</div>
							<p role="status" className="mt-2 text-mut text-sm">
								正在打包，已经收到 {size(packed)}
							</p>
						</div>
					)}
					<Button
						kind="primary"
						onClick={async () => {
							setPacked(0);
							try {
								await download("backup", undefined, setPacked);
							} finally {
								setPacked(null);
							}
							await refresh("status");
						}}
					>
						下载备份
					</Button>
				</Card>
				<dl className="flex flex-col gap-2.5">
					<Fact
						label="版本"
						value={[status.version, status.build && `(${status.build.slice(0, 7)})`].filter(Boolean).join(" ")}
						className="bg-sky"
					/>
					<Fact label="已经运行" value={elapsed(Date.now() - Date.parse(status.started_at))} className="bg-lemon" />
					<Fact label="占用空间" value={size(status.bytes)} className="bg-pink" />
				</dl>
			</Column>
			<Column className="gap-4.5">
				<Updates currentVersion={status.version} />
				<Transfer />
				<Card tone="off" title="从备份恢复">
					<ol className="flex list-decimal flex-col gap-2 pl-5">
						<li>停下 MofuBot。</li>
						<li>删掉数据目录里以 mofubot.db 开头的文件，把备份解压进去。</li>
						<li>放回单独保存的加密密钥，再启动。</li>
					</ol>
					<Hint>没有加密密钥也能启动，但保存过的模型密钥和平台密钥都要重新填一遍。</Hint>
				</Card>
			</Column>
		</Columns>
	);
}
