import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { RobotPicker } from "#admin/entities/persona/ui/RobotPicker.tsx";
import { accountOf, blank } from "#admin/entities/platform/lib/platform.ts";
import type { Platform, PlatformKind } from "#admin/entities/platform/model/types.ts";
import { type Site, siteName } from "#admin/entities/site/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { refresh } from "#admin/shared/api/query.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Field } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { createSite } from "./AddSite.tsx";
import { KeyDialog } from "./KeyDialog.tsx";
import { Credentials, Manners, Name } from "./PlatformFields.tsx";
import { ScanDialog } from "./ScanDialog.tsx";

export function AddPlatform({
	kind,
	sites,
	library,
	robot,
}: {
	kind: PlatformKind;
	sites: Site[];
	library: PersonaLibrary;
	robot: string;
}) {
	const navigate = useNavigate();
	const [value, setValue] = useState(() => ({ ...blank(kind), persona_id: robot }));
	const [chosen, setChosen] = useState("");
	const [scanning, setScanning] = useState("");
	const [made, setMade] = useState<{ id: string; key: string } | null>(null);
	const [state, run] = useAction();
	const site = chosen || sites[0]?.id;
	const open = async (id: string) => {
		await refresh();
		await navigate({ to: "/channels/platform/$platform", params: { platform: id } });
	};
	/** 记忆和内容要归在一个网站下面，还没有时先建一个空的 */
	const home = async () => {
		if (site) return site;
		const { id } = await createSite("我的网站", robot);
		setChosen(id);
		return id;
	};
	const put = (to: string, account: typeof value) =>
		api<{ platform: Platform; key: string }>("PUT", `sites/${to}/platforms`, accountOf(account));
	const fields = { kind, value, onChange: setValue };
	return (
		<Card dotted tape title={kind.label} hint={kind.help}>
			<form
				className="flex flex-col gap-4.5"
				onSubmit={(e) => {
					e.preventDefault();
					void run(async () => {
						const to = await home();
						if (kind.scan) return setScanning(to);
						const { platform, key } = await put(to, value);
						if (key) setMade({ id: platform.id, key });
						else await open(platform.id);
					});
				}}
			>
				{kind.steps.length > 0 && (
					<ol className="flex flex-col gap-2 rounded-3xl bg-paper px-4 py-3.5">
						{kind.steps.map((step, i) => (
							<li key={step} className="flex gap-2.5">
								<span className="font-cute text-lg/6">{i + 1}</span>
								<span className="wrap-anywhere min-w-0">{step}</span>
							</li>
						))}
					</ol>
				)}
				<Credentials {...fields} />
				<Name {...fields} />
				<div>
					<h3 className="font-cute text-lg/6.5">由谁接待</h3>
					<RobotPicker
						library={library}
						value={value.persona_id}
						onPick={(persona_id) => setValue({ ...value, persona_id })}
						shown={3}
						className="grid-cols-3"
					/>
				</div>
				<Manners {...fields} />
				{sites.length > 1 && (
					<Field label="用哪个网站的内容" help="它在这里能查那个网站的内容，记住的事也归在那里。">
						<Choice value={site ?? ""} onChange={setChosen} options={sites.map((s) => ({ value: s.id, label: siteName(s) }))} />
					</Field>
				)}
				{sites.length === 0 && <Hint>记忆要归在一个网站下面。现在还没有网站，会先建一个空的，以后随时可以接上真的。</Hint>}
				<Button type="submit" kind="primary" state={state}>
					{kind.scan ? "扫码连接" : kind.key ? "生成密钥" : "连接"}
				</Button>
			</form>
			{scanning && (
				<ScanDialog
					base={`sites/${scanning}`}
					onClose={() => setScanning("")}
					onDone={async (platform) => {
						// 扫码时只知道是谁的账号，名称和规矩接上以后再写进去
						await put(scanning, { ...value, id: platform.id, config: platform.config });
						setScanning("");
						await open(platform.id);
					}}
				/>
			)}
			{made && <KeyDialog name={value.name} value={made.key} onClose={() => void open(made.id)} />}
		</Card>
	);
}
