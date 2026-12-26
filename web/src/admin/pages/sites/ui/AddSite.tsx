import { useState } from "react";
import { change } from "#admin/shared/api/query.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Copyable } from "#admin/shared/ui/copy.tsx";
import { Field, Text } from "#admin/shared/ui/field.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Card } from "#admin/shared/ui/page.tsx";

export function AddSite() {
	const [name, setName] = useState("");
	const [created, setCreated] = useState<{ name: string; key: string } | null>(null);
	const [state, run] = useAction();
	return (
		<Card dotted tape title="添加网站" hint="把密钥填进网站，它会自己连过来。">
			<form
				className="flex flex-col gap-3.5"
				onSubmit={(e) => {
					e.preventDefault();
					void run(async () => {
						const { key } = await change<{ key: string }>("POST", "sites", { name });
						setCreated({ name, key });
						setName("");
					});
				}}
			>
				<Field label="名称">
					<Text required value={name} onChange={setName} placeholder="比如：山月书房" />
				</Field>
				<Button type="submit" kind="primary" state={state}>
					生成密钥
				</Button>
			</form>
			{created ? (
				<div className="pop flex flex-col gap-2" role="status">
					<p className="text-sm">“{created.name}”的密钥，只显示这一次。</p>
					<Copyable text={created.key} label="复制密钥" />
				</div>
			) : (
				<div className="flex items-center gap-3.5">
					<Icon name="key" size={56} className="-rotate-8" />
					<p className="text-mut text-sm">密钥只显示一次，放在网站的服务端，不要写进页面。</p>
				</div>
			)}
		</Card>
	);
}
