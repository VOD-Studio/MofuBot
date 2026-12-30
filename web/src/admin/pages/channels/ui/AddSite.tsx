import { Link } from "@tanstack/react-router";
import { useState } from "react";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { RobotPicker } from "#admin/entities/persona/ui/RobotPicker.tsx";
import { api } from "#admin/shared/api/client.ts";
import { refresh } from "#admin/shared/api/query.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Copyable } from "#admin/shared/ui/copy.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Field, Text } from "#admin/shared/ui/field.tsx";
import { Card } from "#admin/shared/ui/page.tsx";

/** 建一个网站，让这个机器人接待 */
export async function createSite(name: string, robot: string) {
	const { site, key } = await api<{ site: { id: string }; key: string }>("POST", "sites", { name });
	if (robot) await api("PUT", `sites/${site.id}/persona`, { persona_id: robot });
	return { id: site.id, name, key };
}

export function AddSite({ library, robot }: { library: PersonaLibrary; robot: string }) {
	const [name, setName] = useState("");
	const [picked, setPicked] = useState(robot);
	const [created, setCreated] = useState<Awaited<ReturnType<typeof createSite>> | null>(null);
	const [state, run] = useAction();
	if (created)
		return (
			<Card dotted tape title={created.name} hint="把密钥填进网站，它会自己连过来。">
				<div className="flex flex-col gap-3" role="status">
					<Copyable text={created.key} label="复制密钥" />
					<Hint>密钥只显示这一次。放在网站的服务端，不要写进页面。</Hint>
					<Link
						to="/channels/site/$site/{-$tab}"
						params={{ site: created.id, tab: undefined }}
						className="self-start rounded-lg underline underline-offset-4"
					>
						去它的设置
					</Link>
				</div>
			</Card>
		);
	return (
		<Card dotted tape title="网站" hint="先生成一把密钥，把它填进网站，网站会自己连过来。">
			<form
				className="flex flex-col gap-4"
				onSubmit={(e) => {
					e.preventDefault();
					void run(async () => {
						setCreated(await createSite(name, picked));
						await refresh("sites", "personas");
					});
				}}
			>
				<Field label="名称">
					<Text required value={name} onChange={setName} placeholder="比如：山月书房" />
				</Field>
				<div>
					<h3 className="font-cute text-lg/6.5">由谁接待</h3>
					<RobotPicker library={library} value={picked} onPick={setPicked} shown={3} className="grid-cols-3" />
				</div>
				<Button type="submit" kind="primary" state={state}>
					生成密钥
				</Button>
			</form>
		</Card>
	);
}
