import { useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { surfaces } from "#admin/entities/plugin/lib/apps.ts";
import { channelTag } from "#admin/entities/plugin/lib/channels.ts";
import type { Plugin } from "#admin/entities/plugin/model/types.ts";
import { Screen } from "#admin/entities/plugin/ui/Screen.tsx";
import { useData } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { keyOf, routeOf, searchOf } from "#admin/shared/tree/route.ts";
import { ButtonLink } from "#admin/shared/ui/button.tsx";
import { Tag } from "#admin/shared/ui/display.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Gone } from "./Gone.tsx";

const FROM = "/app/$plugin/$ui";

/** 插件的一个应用，里面的位置写在地址里，可以收藏和后退 */
export function AppPage() {
	const { plugin: id, ui } = useParams({ from: FROM });
	const search = useSearch({ from: FROM });
	const navigate = useNavigate();
	const language = useLanguage();
	const { plugins } = useData<{ plugins: Plugin[] }>("plugins");
	const app = surfaces(plugins, language).find((s) => s.at === "app" && !s.page && s.id === ui && s.plugin.manifest.id === id);
	if (!app) return <Gone plugins={plugins} id={id} />;
	const route = routeOf(search);
	const limit = channelTag(app.plugin.manifest.channels);
	return (
		<Page
			title={app.title}
			// 换了页面从头看起，只改参数时不动
			view={`${id}/${ui}${keyOf({ path: route.path })}`}
			badge={limit && <Tag tone="sky">{limit}</Tag>}
			actions={
				<ButtonLink to="/plugins/$plugin/{-$tab}" params={{ plugin: id, tab: undefined }}>
					插件设置
				</ButtonLink>
			}
		>
			<Screen
				key={app.key}
				plugin={id}
				ui={ui}
				title={app.title}
				view={app.view}
				fill
				route={route}
				go={({ path, query }, replace) =>
					navigate({
						to: FROM,
						params: { plugin: id, ui },
						search: searchOf({ at: path, q: query }),
						replace,
						resetScroll: false,
					})
				}
			/>
		</Page>
	);
}
