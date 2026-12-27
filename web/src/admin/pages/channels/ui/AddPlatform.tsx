import { useState } from "react";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { RobotPicker } from "#admin/entities/persona/ui/RobotPicker.tsx";
import { accountOf, blank } from "#admin/entities/platform/lib/platform.ts";
import type { Platform, PlatformKind } from "#admin/entities/platform/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import { api } from "#admin/shared/api/client.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Steps, useAdding } from "./adding.tsx";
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
	const [value, setValue] = useState(() => ({ ...blank(kind), persona_id: robot }));
	const { site, home, open, choice } = useAdding(sites, robot);
	const [scanning, setScanning] = useState("");
	const [made, setMade] = useState<{ id: string; key: string } | null>(null);
	const [state, run] = useAction();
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
				<Steps steps={kind.steps} />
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
				<Manners {...fields} site={site?.hello.name ?? ""} />
				{choice}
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
