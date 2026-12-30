import { useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { type Site, siteName } from "#admin/entities/site/model/types.ts";
import { refresh } from "#admin/shared/api/query.ts";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Field } from "#admin/shared/ui/field.tsx";
import { createSite } from "./AddSite.tsx";

/** 加平台账号时归在哪个网站，以及加好以后去它的页面 */
export function useAdding(sites: Site[], robot: string) {
	const navigate = useNavigate();
	const [chosen, setChosen] = useState("");
	const site = sites.find((s) => s.id === chosen) ?? sites[0];
	return {
		site,
		/** 记忆和内容要归在一个网站下面，还没有时先建一个空的 */
		home: async () => {
			const known = chosen || site?.id;
			if (known) return known;
			const { id } = await createSite("我的网站", robot);
			setChosen(id);
			return id;
		},
		open: async (id: string) => {
			await refresh("sites", "platforms", "personas");
			await navigate({ to: "/channels/platform/$platform", params: { platform: id } });
		},
		choice:
			sites.length === 0 ? (
				<Hint>记忆要归在一个网站下面。现在还没有网站，会先建一个空的，以后随时可以接上真的。</Hint>
			) : (
				sites.length > 1 && (
					<Field label="用哪个网站的内容" help="它在这里能查那个网站的内容，记住的事也归在那里。">
						<Choice
							value={site?.id ?? ""}
							onChange={setChosen}
							options={sites.map((s) => ({ value: s.id, label: siteName(s) }))}
						/>
					</Field>
				)
			),
	};
}

export const Steps = ({ steps }: { steps: string[] }) =>
	steps.length > 0 && (
		<ol className="flex flex-col gap-2 rounded-3xl bg-paper px-4 py-3.5">
			{steps.map((step, i) => (
				<li key={step} className="flex gap-2.5">
					<span className="font-cute text-lg/6">{i + 1}</span>
					<span className="wrap-anywhere min-w-0">{step}</span>
				</li>
			))}
		</ol>
	);
