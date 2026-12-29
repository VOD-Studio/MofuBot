import {
	createHashHistory,
	createRootRoute,
	createRoute,
	createRouter,
	lazyRouteComponent,
	Navigate,
	useRouter,
} from "@tanstack/react-router";
import type { FunctionComponent } from "react";
import { PLACES } from "#admin/entities/place/model/usePlaces.ts";
import { SHELF } from "#admin/entities/plugin/model/types.ts";
import type { Site } from "#admin/entities/site/model/types.ts";
import * as site from "#admin/pages/channels/model/tabs.ts";
import { OVERVIEW } from "#admin/pages/home/model/types.ts";
import * as robots from "#admin/pages/robots/model/tabs.ts";
import * as skills from "#admin/pages/skills/model/tabs.ts";
import * as system from "#admin/pages/system/model/tabs.ts";
import * as talks from "#admin/pages/talks/model/tabs.ts";
import { prepare, queryClient, refresh } from "#admin/shared/api/query.ts";
import { useLanguage } from "#admin/shared/i18n/i18n.ts";
import { searchOf } from "#admin/shared/tree/route.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Loading, Skeleton } from "#admin/shared/ui/display.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { USAGE } from "#admin/widgets/usage/model/types.ts";
import { FIRST, Layout, PAGES } from "./Layout.tsx";
import { moved } from "./moved.ts";

const Pending = () => (
	<main className="flex min-w-0 flex-1 flex-col gap-6 max-md:m-2.5 max-md:mb-32 max-md:rounded-[34px] max-md:bg-card max-md:p-4 md:my-4 md:mr-4 md:overflow-hidden md:rounded-[38px] md:bg-card md:px-8 md:pt-6.5">
		<div className="flex justify-between">
			<Skeleton className="h-11 w-40 rounded-2xl" />
			<Skeleton className="h-11 w-28 rounded-2xl" />
		</div>
		<Loading tall />
	</main>
);

/** 页面读取失败时显示，重试成功后回到原来的页面 */
function Failed({ reset }: { reset: () => void }) {
	useLanguage();
	const router = useRouter();
	return (
		<Page title="没有读到">
			<Empty>
				<p className="mb-4">可能是网络断了，或者服务正在重启。</p>
				<Button
					kind="primary"
					onClick={async () => {
						await refresh();
						await router.invalidate();
						reset();
					}}
				>
					再试一次
				</Button>
			</Empty>
		</Page>
	);
}

const root = createRootRoute({
	component: Layout,
	notFoundComponent: () => <Navigate to="/" replace />,
});

type Load = () => Promise<FunctionComponent>;
/** 打开时才下载的页面。路由只在地址变化时重新显示它，换语言要另外通知 */
function localized(load: Load) {
	const Shown = lazyRouteComponent(async () => ({ default: await load() }));
	const Localized = () => {
		useLanguage();
		return <Shown />;
	};
	// 路由靠它提前下载，和数据一起等
	return Object.assign(Localized, { preload: Shown.preload });
}

/** 地址里 ? 后面的编号，不是文字的不要 */
const text = (value: unknown) => (typeof value === "string" && value ? value : undefined);
/** 看哪个网站的内容 */
const siteSearch = (search: Record<string, unknown>): { site?: string } => ({ site: text(search.site) });

/** 选中的网站，没有选时是第一个 */
const siteOf = (id?: string) => {
	const sites = queryClient.getQueryData<{ sites: Site[] }>(["sites"])?.sites ?? [];
	return (sites.find((s) => s.id === id) ?? sites[0])?.id;
};

// 栏目有自己的占位，只等标题用到的数据，栏目的数据同时开始读
const routeTree = root.addChildren([
	createRoute({
		getParentRoute: () => root,
		path: "/",
		component: localized(() => import("#admin/pages/home/ui/HomePage.tsx").then((m) => m.HomePage)),
		loader: async () => void (await prepare([...PLACES, "models", OVERVIEW, USAGE, "plugins", SHELF])),
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/robots/{-$tab}/{-$robot}",
		validateSearch: siteSearch,
		component: localized(() => import("#admin/pages/robots/ui/RobotsPage.tsx").then((m) => m.RobotsPage)),
		loader: async ({ params }) => {
			void prepare(robots.tabNeeds(params.tab));
			await prepare(["personas", "plugins"]);
		},
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/channels",
		component: localized(() => import("#admin/pages/channels/ui/ChannelsPage.tsx").then((m) => m.ChannelsPage)),
		loader: async () => void (await prepare(PLACES)),
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/channels/new/{-$kind}",
		/** robot 是让谁去 */
		validateSearch: (search: Record<string, unknown>): { robot?: string } => ({ robot: text(search.robot) }),
		component: localized(() => import("#admin/pages/channels/ui/AddPage.tsx").then((m) => m.AddPage)),
		loader: async () => void (await prepare(PLACES)),
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/channels/platform/$platform",
		component: localized(() => import("#admin/pages/channels/ui/PlatformPage.tsx").then((m) => m.PlatformPage)),
		loader: async ({ params }) => {
			void prepare(["plugins", site.placeNeeds(params.platform)]);
			await prepare(PLACES);
		},
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/channels/site/$site/{-$tab}",
		component: localized(() => import("#admin/pages/channels/ui/SitePage.tsx").then((m) => m.SitePage)),
		loader: async ({ params }) => {
			void prepare(site.tabNeeds(params.site, params.tab));
			await prepare(["sites"]);
		},
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/talks/{-$tab}",
		validateSearch: siteSearch,
		loaderDeps: ({ search }) => search,
		component: localized(() => import("#admin/pages/talks/ui/TalksPage.tsx").then((m) => m.TalksPage)),
		loader: async ({ params, deps }) => {
			await prepare(PLACES);
			const id = siteOf(deps.site);
			if (id) void prepare(talks.tabNeeds(id, params.tab));
		},
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/skills/{-$tab}",
		/** market 是看市场里的插件 */
		validateSearch: (search: Record<string, unknown>): { market?: boolean } => (search.market === true ? { market: true } : {}),
		component: localized(() => import("#admin/pages/skills/ui/SkillsPage.tsx").then((m) => m.SkillsPage)),
		loader: ({ params }) => void prepare(skills.tabNeeds(params.tab)),
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/plugin/$plugin/$page",
		component: localized(() => import("#admin/pages/apps/ui/PluginPage.tsx").then((m) => m.PluginPage)),
		loader: async () => void (await prepare(["plugins"])),
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/plugins/$plugin/{-$tab}",
		validateSearch: searchOf,
		component: localized(() => import("#admin/pages/plugins/ui/DetailPage.tsx").then((m) => m.DetailPage)),
		loader: async () => void (await prepare(["plugins", "sites", "platforms"])),
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/market/$plugin",
		/** source 是哪个目录里的，同一个插件可能在几个目录里都有 */
		validateSearch: (search: Record<string, unknown>): { source?: string } => ({ source: text(search.source) }),
		component: localized(() => import("#admin/pages/plugins/ui/OfferPage.tsx").then((m) => m.OfferPage)),
		loader: async () => void (await prepare(["market", "status"])),
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/apps",
		component: localized(() => import("#admin/pages/apps/ui/AppsPage.tsx").then((m) => m.AppsPage)),
		loader: async () => void (await prepare(["plugins", SHELF])),
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/app/$plugin/$ui",
		validateSearch: searchOf,
		component: localized(() => import("#admin/pages/apps/ui/AppPage.tsx").then((m) => m.AppPage)),
		loader: async () => void (await prepare(["plugins"])),
	}),
	createRoute({
		getParentRoute: () => root,
		path: "/system/{-$tab}",
		component: localized(() => import("#admin/pages/system/ui/SystemPage.tsx").then((m) => m.SystemPage)),
		loader: ({ params }) => void prepare(system.tabNeeds(params.tab)),
	}),
]);

/** 后台嵌在任意路径下，也没有服务端路由，因此页面地址写在 # 之后 */
export function makeRouter() {
	const now = moved(location.hash);
	if (now) history.replaceState(null, "", `#${now}`);
	const router = createRouter({
		routeTree,
		history: createHashHistory(),
		scrollRestoration: true,
		defaultPreload: "intent",
		// 是否需要重新读取由查询缓存决定
		defaultPreloadStaleTime: 0,
		// 很快就能读完时留在原来的页面，不闪一下占位
		defaultPendingMs: 400,
		defaultPendingComponent: Pending,
		defaultErrorComponent: Failed,
	});
	// 第一页显示后，趁空闲把其他页面也读好，点过去时直接显示
	const stop = router.subscribe("onRendered", () => {
		stop();
		setTimeout(async () => {
			for (const { to } of PAGES) await router.preloadRoute({ to, params: FIRST }).catch(() => undefined);
		}, 1_000);
	});
	return router;
}

declare module "@tanstack/react-router" {
	interface Register {
		router: ReturnType<typeof makeRouter>;
	}
}
