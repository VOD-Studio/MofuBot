import type { Plugin } from "#admin/entities/plugin/model/types.ts";
import { ButtonLink } from "#admin/shared/ui/button.tsx";
import { Empty } from "#admin/shared/ui/display.tsx";
import { Page } from "#admin/shared/ui/page.tsx";

/** 插件停用、卸载或者换了版本，页面跟着没有了 */
export function Gone({ plugins, id }: { plugins: Plugin[]; id: string }) {
	const plugin = plugins.find((p) => p.manifest.id === id);
	return (
		<Page title="没有这个页面">
			<Empty>
				<p className="mb-4">{`“${plugin?.manifest.name ?? id}”已经停用或卸载，它的页面也跟着收起来了。`}</p>
				{plugin ? (
					<ButtonLink to="/plugins/$plugin/{-$tab}" params={{ plugin: id, tab: undefined }}>
						插件设置
					</ButtonLink>
				) : (
					<ButtonLink to="/skills/{-$tab}" params={{ tab: "plugins" }}>
						全部插件
					</ButtonLink>
				)}
			</Empty>
		</Page>
	);
}
