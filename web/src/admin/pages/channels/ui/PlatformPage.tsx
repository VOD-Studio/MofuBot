import { Navigate, useNavigate, useParams } from "@tanstack/react-router";
import { useState } from "react";
import { RobotPicker } from "#admin/entities/persona/ui/RobotPicker.tsx";
import { assign } from "#admin/entities/place/api/assign.ts";
import { type Place, usePlaces } from "#admin/entities/place/model/usePlaces.ts";
import { accountOf } from "#admin/entities/platform/lib/platform.ts";
import type { Platform, PlatformAccount, PlatformKind } from "#admin/entities/platform/model/types.ts";
import type { LogEntry } from "#admin/entities/service/model/types.ts";
import { siteName } from "#admin/entities/site/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { change, refresh, useData } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button, Mini } from "#admin/shared/ui/button.tsx";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint, Problem, Tag } from "#admin/shared/ui/display.tsx";
import { Field, Text } from "#admin/shared/ui/field.tsx";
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
					<Recent id={id} />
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
				{state === "error" && <Reconnect path={path} platform={platform} kind={kind} error={error} />}
				<Card tone="off" title={`${place.type} 账号`} hint={name && name !== place.type ? name : undefined}>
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

/** 连不上时说明原因。令牌或密钥失效的话，在这里换一把就重新连接 */
function Reconnect({ path, platform, kind, error }: { path: string; platform: Platform; kind: PlatformKind; error: string }) {
	const [value, setValue] = useState("");
	const [state, run] = useAction();
	const secret = kind.fields.find((f) => f.secret);
	return (
		<Card tone="pink" tape title="没连上">
			<Problem>{error}</Problem>
			{secret && (
				<form
					className="flex flex-col gap-3.5"
					onSubmit={(e) => {
						e.preventDefault();
						void run(async () => {
							await change("PUT", path, { ...accountOf(platform), config: { ...platform.config, [secret.id]: value } });
							setValue("");
						});
					}}
				>
					<Field label={`换一个${secret.label}`} help="失效或者重置过时，把新的粘贴到这里。">
						<Text required type="password" value={value} onChange={setValue} />
					</Field>
					<Button type="submit" kind="primary" state={state}>
						重新连接
					</Button>
				</form>
			)}
		</Card>
	);
}

/** 最近几次连上和断开 */
function Recent({ id }: { id: string }) {
	const { entries } = useData<{ entries: LogEntry[] }>(`logs?account=${id}&limit=5`, () => 10_000);
	if (entries.length === 0) return null;
	return (
		<Card title="最近的连接">
			<ul className="flex flex-col gap-1.5 text-mut text-sm">
				{entries.map((e) => (
					<li key={e.at} className="wrap-anywhere">
						{when(e.at)} {e.level === "info" ? "连上了" : "断开了"}
						{e.about?.error && ` · ${served(e.about.error)}`}
					</li>
				))}
			</ul>
		</Card>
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
