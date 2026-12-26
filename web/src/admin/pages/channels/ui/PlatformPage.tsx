import { Navigate, useNavigate, useParams } from "@tanstack/react-router";
import { useState } from "react";
import { RobotPicker } from "#admin/entities/persona/ui/RobotPicker.tsx";
import { assign } from "#admin/entities/place/api/assign.ts";
import { type Place, usePlaces } from "#admin/entities/place/model/usePlaces.ts";
import { accountOf } from "#admin/entities/platform/lib/platform.ts";
import type { Platform, PlatformAccount, PlatformKind } from "#admin/entities/platform/model/types.ts";
import { siteName } from "#admin/entities/site/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { change, refresh } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Card, Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { when } from "#common/format.ts";
import { Back } from "./Back.tsx";
import { KeyDialog } from "./KeyDialog.tsx";
import { Credentials, Manners, Name } from "./PlatformFields.tsx";
import { ScanDialog } from "./ScanDialog.tsx";

export function PlatformPage() {
	const { platform: id } = useParams({ from: "/channels/platform/$platform" });
	const { places, library } = usePlaces();
	const place = places.find((p) => p.id === id);
	const { platform, kind } = place ?? {};
	if (!place || !platform || !kind) return <Navigate to="/channels" replace />;
	const path = `sites/${place.site.id}/platforms`;
	return (
		<Page
			title={place.name}
			back={<Back />}
			badge={<Tag tone={place.state.tone}>{place.state.label}</Tag>}
			actions={
				<Button onClick={() => change("PUT", path, { ...accountOf(platform), enabled: !platform.enabled })}>
					{platform.enabled ? "停用" : "启用"}
				</Button>
			}
		>
			<Columns at="xl" className="lg:max-xl:grid-cols-2 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_20rem]">
				<Settings key={id} place={place} platform={platform} kind={kind}>
					<Card title="由谁接待">
						<RobotPicker library={library} value={place.robot.id} onPick={(robot) => assign(place, robot)} />
						<Hint>点一下就换，不用保存。换人以后，它在这里的记忆还在。</Hint>
					</Card>
				</Settings>
				<Column className="gap-6 lg:max-xl:col-span-2">
					<Links path={`${path}/${id}/links`} links={platform.links} />
					<Hint>记忆、内容和功能都用“{siteName(place.site)}”的。</Hint>
					<Remove path={`${path}/${id}`} name={place.name} />
				</Column>
			</Columns>
		</Page>
	);
}

function Settings({
	place,
	platform,
	kind,
	children,
}: {
	place: Place;
	platform: Platform;
	kind: PlatformKind;
	children: React.ReactNode;
}) {
	const [draft, setDraft] = useState<PlatformAccount | null>(null);
	const [scanning, setScanning] = useState(false);
	const [key, setKey] = useState("");
	const value = draft ?? platform;
	const path = `sites/${place.site.id}/platforms`;
	const { state, error, hint, name } = platform.status;
	const fields = { kind, value, onChange: setDraft };
	const save = async () => {
		// 正在编辑时可能换过人，那一项以服务端的为准
		await change("PUT", path, { ...accountOf(value), persona_id: platform.persona_id, enabled: platform.enabled });
		setDraft(null);
	};
	return (
		<>
			<Column className="gap-7">
				<Card
					tone={state === "error" ? "pink" : "off"}
					tape={state === "error"}
					title={state === "error" ? "没连上" : `${place.type} 账号`}
					hint={name && name !== place.type ? name : undefined}
				>
					{state === "error" && <Problem>{error}</Problem>}
					{hint && platform.enabled && <Hint>{served(hint)}</Hint>}
					<Credentials {...fields} />
					<Name {...fields} />
					{kind.scan && <Button onClick={() => setScanning(true)}>重新扫码</Button>}
					{kind.key && (
						<Button
							icon="key"
							confirm="换一把密钥？旧的马上不能用。"
							onClick={async () => setKey((await change<{ key: string }>("POST", `${path}/${platform.id}/key`)).key)}
						>
							换一把密钥
						</Button>
					)}
				</Card>
			</Column>
			<Column className="gap-7">
				{children}
				<Card title="在这里的规矩">
					<Manners {...fields} />
				</Card>
				<SaveBar dirty={draft !== null} onSave={save} />
			</Column>
			{scanning && <ScanDialog base={`sites/${place.site.id}`} platform={platform} onClose={() => setScanning(false)} />}
			{key && <KeyDialog name={platform.name} value={key} onClose={() => setKey("")} />}
		</>
	);
}

const Links = ({ path, links }: { path: string; links: Platform["links"] }) => (
	<Card tone="off" title="绑定的人" hint="私聊时会想起他们在网站上说过的事。">
		{links.length === 0 && <Hint>还没有人绑定。</Hint>}
		<ul className="flex flex-col gap-3">
			{links.map((l) => (
				<li key={l.person} className="flex items-center gap-3">
					<Die name={l.name || l.person} round size={40} />
					<span className="min-w-0 flex-1">
						<span className="block truncate">{l.name || l.person}</span>
						<span className="block truncate text-mut text-sm">
							网站用户 {l.owner.replace(/^user:/, "")}，{when(l.created_at)}
						</span>
					</span>
					<Mini
						icon="close"
						label={`解除 ${l.name || l.person} 的绑定`}
						confirm={`解除“${l.name || l.person}”的绑定？`}
						onClick={() => change("DELETE", `${path}?person=${encodeURIComponent(l.person)}`)}
					/>
				</li>
			))}
		</ul>
	</Card>
);

function Remove({ path, name }: { path: string; name: string }) {
	const navigate = useNavigate();
	return (
		<Button
			kind="danger"
			icon="trash"
			confirm={`删除“${name}”？它在那里的聊天记录和记忆会一起删除。`}
			onClick={async () => {
				await api("DELETE", path);
				await navigate({ to: "/channels", replace: true });
				await refresh();
			}}
		>
			删除这个地方
		</Button>
	);
}
