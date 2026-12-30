import { Navigate, useParams } from "@tanstack/react-router";
import { useState } from "react";
import { RobotPicker } from "#admin/entities/persona/ui/RobotPicker.tsx";
import { assign } from "#admin/entities/place/api/assign.ts";
import { type Place, usePlaces } from "#admin/entities/place/model/usePlaces.ts";
import { accountOf } from "#admin/entities/platform/lib/platform.ts";
import type { Platform, PlatformAccount, PlatformKind } from "#admin/entities/platform/model/types.ts";
import { siteName } from "#admin/entities/site/model/types.ts";
import { PlacePlugins } from "#admin/features/place-plugins/ui/PlacePlugins.tsx";
import { change } from "#admin/shared/api/query.ts";
import { served } from "#admin/shared/i18n/i18n.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Card, Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { Back } from "./Back.tsx";
import { KeyDialog } from "./KeyDialog.tsx";
import { Credentials, Manners, Name } from "./PlatformFields.tsx";
import { Links, Recent, Reconnect, Remove } from "./PlatformParts.tsx";
import { ScanDialog } from "./ScanDialog.tsx";
import { Telegram } from "./Telegram.tsx";

export function PlatformPage() {
	const { platform: id } = useParams({ from: "/channels/platform/$platform" });
	const { places, library } = usePlaces({ live: true });
	const place = places.find((p) => p.id === id);
	const { platform, kind } = place ?? {};
	if (!place || !platform || !kind) return <Navigate to="/channels" replace />;
	const path = `sites/${place.site.id}/platforms`;
	const telegram = kind.id === "telegram";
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
				{telegram ? (
					<Telegram key={id} place={place} platform={platform} kind={kind} library={library} />
				) : (
					<>
						<Settings key={id} place={place} platform={platform} kind={kind}>
							<Card title="由谁接待" help="点一下就换，不用保存。换人以后，它在这里的记忆还在。">
								<RobotPicker library={library} value={place.robot.id} onPick={(robot) => assign(place, robot)} />
							</Card>
						</Settings>
						<Column className="gap-6 lg:max-xl:col-span-2">
							<PlacePlugins where={{ site: place.site.id, platform: id, kind: kind.id }} />
							<Links path={`${path}/${id}/links`} platform={platform} place={place} />
							<Recent id={id} />
							<Hint>记忆、内容和功能都用“{siteName(place.site)}”的。</Hint>
							<Remove path={`${path}/${id}`} name={place.name} />
						</Column>
					</>
				)}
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
					<Manners {...fields} site={place.site.hello.name} />
				</Card>
				<SaveBar dirty={draft !== null} onSave={save} />
			</Column>
			{scanning && <ScanDialog base={`sites/${place.site.id}`} platform={platform} onClose={() => setScanning(false)} />}
			{key && <KeyDialog name={platform.name} value={key} onClose={() => setKey("")} />}
		</>
	);
}
