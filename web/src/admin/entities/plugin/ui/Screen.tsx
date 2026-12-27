import { useState } from "react";
import { token, Unauthorized } from "#admin/shared/api/client.ts";
import { Frame } from "#admin/shared/frame/Frame.tsx";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { hostAt } from "#admin/shared/tree/host.ts";
import { useScreen } from "#admin/shared/tree/screen.ts";
import { Tree } from "#admin/shared/tree/Tree.tsx";
import type { Route } from "#admin/shared/tree/types.ts";
import { useWide } from "#admin/shared/ui/scroll.tsx";
import { codeOf } from "../lib/text.ts";
import type { UIInfo } from "../model/types.ts";

const host = hostAt(
	"../v1",
	"admin",
	() => ({ authorization: `Bearer ${token.get()}` }),
	(e) => (e.status === 401 ? new Unauthorized() : e),
);
/** 图片在后台里的地址 */
export const picture = host.picture;

interface Props {
	plugin: string;
	ui: string;
	/** 界面的名称，读屏时用 */
	title: string;
	view?: UIInfo["view"];
	/** 在哪个机器人的页面里，由所在的地方决定 */
	context?: Record<string, string>;
	/** 放在很小的地方，不接收推送 */
	compact?: boolean;
	/** 占满页面剩下的高度，屏幕够宽时才有用 */
	fill?: boolean;
}

/** 插件的界面，位置写在页面地址里 */
export function Screen(props: Props & { route: Route; go: (to: Route, replace: boolean) => void }) {
	return props.view === "app" ? <Web {...props} /> : <Composed {...props} />;
}

type Placed = Parameters<typeof Screen>[0];

function Composed({ plugin, ui, route, go, context, compact, fill }: Placed) {
	const lang = codeOf(useLanguage());
	const wide = useWide();
	const screen = useScreen({ host, plugin, ui, lang, route, go, context, quiet: compact });
	return <Tree screen={screen} compact={compact} fill={fill && wide} />;
}

function Web({ plugin, ui, title, route, go, context, fill }: Placed) {
	const lang = codeOf(useLanguage());
	return (
		<Frame
			host={host}
			plugin={plugin}
			ui={ui}
			title={title}
			lang={lang}
			route={route}
			go={go}
			context={context}
			fill={fill}
			className={cn("rounded-[34px]", fill && "min-h-[70dvh] lg:min-h-0")}
		/>
	);
}

/** 插件的界面，位置只记在这里，离开后从头开始 */
export function Inset(props: Props) {
	const [route, setRoute] = useState<Route>({ path: "/", query: {} });
	return <Screen {...props} route={route} go={setRoute} />;
}
