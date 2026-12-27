import { useQuery } from "@tanstack/react-query";
import { useParams } from "@tanstack/react-router";
import { codeOf, pagesOf } from "#admin/entities/plugin/lib/text.ts";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";
import { api, Silent } from "#admin/shared/api/client.ts";
import { change, queryClient, read, useData } from "#admin/shared/api/query.ts";
import { served, useLanguage } from "#admin/shared/i18n/i18n.ts";
import { Button, ButtonLink } from "#admin/shared/ui/button.tsx";
import { Empty, Loading, Tag } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Card, Page } from "#admin/shared/ui/page.tsx";
import { Tip } from "#admin/shared/ui/tip.tsx";
import type { Act, PageContent } from "../model/types.ts";
import { Sections } from "./Sections.tsx";

/** 插件带来的页面，内容由插件给出，样子由后台决定 */
export function PluginPage() {
	const { plugin: id, page } = useParams({ from: "/plugin/$plugin/$page" });
	const language = useLanguage();
	const { plugins } = useData<{ plugins: Plugin[] }>("plugins");
	const link = pagesOf(plugins, language).find((p) => p.plugin === id && p.page === page);
	const name = plugins.find((p) => p.manifest.id === id)?.manifest.name ?? id;
	const settings = (
		<ButtonLink to="/skills/{-$tab}" params={{ tab: "plugins" }} search={{ plugin: id }}>
			插件设置
		</ButtonLink>
	);
	if (!link)
		return (
			<Page title="没有这个页面">
				<Empty>
					<p className="mb-4">{`“${name}”已经停用或卸载，它的页面也跟着收起来了。`}</p>
					{settings}
				</Empty>
			</Page>
		);
	return (
		<Page
			title={link.title}
			view={`${id}/${page}`}
			badge={
				<span className="flex items-center gap-1">
					<Tag tone="lilac">插件</Tag>
					<Tip>{`这一页由“${name}”插件提供，停用后一起消失。`}</Tip>
				</span>
			}
			actions={settings}
		>
			<Content key={`${id}/${page}`} plugin={id} page={page} title={link.title} />
		</Page>
	);
}

function Content({ plugin, page, title }: { plugin: string; page: string; title: string }) {
	const lang = codeOf(useLanguage());
	const path = `plugins/${plugin}/pages/${page}`;
	const shown = read<PageContent>(`${path}?lang=${lang}`);
	const { data, error, refetch } = useQuery({
		...shown,
		retry: false,
		meta: { quiet: true },
		refetchInterval: ({ state }) => (state.data?.refresh ? state.data.refresh * 1000 : false),
	});
	const act: Act = async (button, fields) => {
		const next = await api<PageContent>("POST", path, { lang, action: button.action, value: button.value, fields });
		queryClient.setQueryData(shown.queryKey, next);
		if (next.notice) toast(next.notice);
	};
	if (error)
		return (
			<Card tone="off" className="max-w-md" title="插件没有回应">
				<p className="text-bad">{error instanceof Silent ? `“${title}”没有回应，可能停了。` : served(error.message)}</p>
				<div className="flex flex-wrap gap-2.5">
					<Button
						onClick={async () => {
							await change("POST", `plugins/${plugin}/restart`);
							await refetch();
						}}
					>
						重新启动
					</Button>
					<Button kind="plain" onClick={() => refetch()}>
						再试一次
					</Button>
				</div>
			</Card>
		);
	if (!data) return <Loading rows={4} />;
	return <Sections sections={data.sections} onAct={act} />;
}
