import { useState } from "react";
import { api, token } from "#admin/shared/api/client.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Field, Text } from "#admin/shared/ui/field.tsx";
import { LanguagePicker } from "#admin/shared/ui/LanguagePicker.tsx";
import logo from "../../../../../../logo/logo-stacked.svg";
import logoDark from "../../../../../../logo/logo-stacked-dark.svg";

export function Login({ done }: { done: () => void }) {
	const [value, setValue] = useState("");
	const [state, run] = useAction();
	return (
		<main className="grid min-h-dvh place-items-center p-4">
			<form
				className="flex w-full max-w-md flex-col gap-6 rounded-[38px] bg-card p-8 shadow-[0_14px_30px_-14px_var(--shade)]"
				onSubmit={(e) => {
					e.preventDefault();
					void run(async () => {
						token.set(value.trim());
						try {
							await api("GET", "sites");
						} catch (error) {
							token.set("");
							throw error;
						}
						done();
					});
				}}
			>
				<h1>
					<picture>
						<source srcSet={logoDark} media="(prefers-color-scheme: dark)" />
						<img src={logo} alt="MofuBot 后台" className="mx-auto h-44" />
					</picture>
				</h1>
				<Field
					label="后台凭据"
					note="从已接入的网站后台打开时会自动登录。也可以填写 MOFUBOT_ADMIN_TOKEN 的值，或数据目录中 admin-token 文件的内容。"
				>
					<Text type="password" required value={value} onChange={setValue} />
				</Field>
				<Button type="submit" kind="primary" state={state}>
					进入
				</Button>
				<LanguagePicker />
			</form>
		</main>
	);
}
