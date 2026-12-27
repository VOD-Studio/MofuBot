import { Link } from "@tanstack/react-router";
import type { ComponentProps, ReactNode } from "react";
import type { Surface } from "../lib/apps.ts";

/** 打开一个应用的链接。旧写法的页面有自己的地址 */
export function AppLink({
	app,
	children,
	...rest
}: { app: Surface; children: ReactNode } & Pick<ComponentProps<"a">, "className" | "onClick" | "aria-current">) {
	const plugin = app.plugin.manifest.id;
	const same = { ...rest, activeProps: {} };
	return app.page ? (
		<Link to="/plugin/$plugin/$page" params={{ plugin, page: app.id }} {...same}>
			{children}
		</Link>
	) : (
		<Link to="/app/$plugin/$ui" params={{ plugin, ui: app.id }} {...same}>
			{children}
		</Link>
	);
}

/** 应用的地址，用来判断是不是正在看 */
export const pathOf = (app: Surface) => `/${app.page ? "plugin" : "app"}/${app.plugin.manifest.id}/${app.id}`;
