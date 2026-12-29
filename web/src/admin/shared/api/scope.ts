/**
 * 判断缓存键是否命中目标路径（精确相等、子路径或带查询参数）。
 */
export function matchesQueryPath(queryPath: string, target: string): boolean {
	return queryPath === target || queryPath.startsWith(`${target}/`) || queryPath.startsWith(`${target}?`);
}

/**
 * 把后台写接口映射到真正受影响的查询键集合，避免保存一处配置时牵连整站无关接口。
 * 返回 null 表示无法归类，调用方退回全量刷新以保底一致性。
 */
export function relatedPaths(rawPath: string): string[] | null {
	const path = (rawPath.split("?")[0] ?? "").replace(/^\/+/, "");
	if (!path) return null;

	// 连接 / 技能 / 搜索
	if (path === "connections" || path.startsWith("connections/")) return ["connections"];

	// 插件货架（侧栏与概览小组件排列）
	if (path === "plugin-shelf") return ["plugin-shelf"];

	// 插件分片暂存上传
	if (path === "plugin-uploads" || path.startsWith("plugin-uploads/")) {
		return ["plugins", "plugin-shelf", "market"];
	}

	// 插件安装、启停、重启、设置、卸载
	if (path === "plugins" || path.startsWith("plugins/")) {
		const m = /^plugins\/([^/]+)\/pages\/.+/.exec(path);
		if (m) return [path, "plugins"];
		const id = /^plugins\/([^/]+)/.exec(path)?.[1];
		if (id) {
			return ["plugins", "plugin-shelf", "market", `plugins/${id}/data`, `plugins/${id}/logs`, `plugins/${id}/diagnostics`];
		}
		return ["plugins", "plugin-shelf", "market"];
	}

	// 插件市场源 / 市场安装
	if (path === "market" || path.startsWith("market/")) return ["market", "plugins", "plugin-shelf"];

	// 按群/按场所启停插件
	if (path.startsWith("places/")) return [path];

	// 模型 / 供应商 / 路由
	if (
		path === "models" ||
		path.startsWith("models/") ||
		path === "providers" ||
		path.startsWith("providers/") ||
		path.startsWith("routes/")
	) {
		return ["models", "balance", "overview"];
	}

	// 角色人设
	if (path === "personas" || path.startsWith("personas/")) return ["personas", "sites", "platforms"];

	// 表情包
	if (path === "stickers" || path.startsWith("stickers/") || path === "sticker-settings" || path.startsWith("sticker-packs/")) {
		return ["stickers", "personas"];
	}

	// 歌曲 / 翻唱
	if (path === "songs" || path.startsWith("songs/") || path === "covers" || path.startsWith("covers/")) {
		return ["songs", "covers"];
	}

	// 音色
	if (path === "voices" || path.startsWith("voices/")) return ["voices", "personas"];

	// 本地共享文件
	if (path === "files" || path.startsWith("files/")) return ["files"];

	// 后台外观 / 主题
	if (path === "look" || path.startsWith("look/")) return ["look"];

	// 更新器
	if (path === "updates" || path.startsWith("updates/")) return ["updates", "status"];

	// 平台账号（含 Telegram 菜单、限流告警、暂停等）
	if (path === "platforms" || path.startsWith("platforms/")) return ["platforms", "sites", "personas"];

	// 站点及其子资源（rooms / settings / memories / learned / documents / journal / grants / platforms / persona）
	const siteMatch = /^sites\/([^/]+)(?:\/([^/]+))?/.exec(path);
	if (siteMatch) {
		const [, siteID, sub] = siteMatch;
		const base = `sites/${siteID}`;
		switch (sub) {
			case undefined:
				return ["sites", "platforms", "personas"];
			case "settings":
				return [`${base}/settings`, "sites", "personas"];
			case "persona":
				return ["sites", "personas", `${base}/settings`];
			case "rooms":
				return [`${base}/rooms`];
			case "memories":
				return [`${base}/memories`];
			case "learned":
				return [`${base}/learned`];
			case "documents":
				return [`${base}/documents`, "sites"];
			case "journal":
				return [`${base}/journal`];
			case "grants":
				return [`${base}/grants`];
			case "platforms":
				return ["platforms", "sites", "personas"];
			case "traces":
				return [`${base}/traces`];
			case "calls":
				return [`${base}/calls`];
			default:
				return [`${base}/${sub}`, "sites"];
		}
	}
	if (path === "sites") return ["sites", "platforms", "personas"];

	return null;
}
