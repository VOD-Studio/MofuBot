import type { ModelConfig, Task, Tested, Use } from "#admin/entities/model/model/types.ts";
import type { IconName } from "#admin/shared/ui/icon.tsx";
import type { Tone } from "#admin/shared/ui/tone.ts";
import type { CatalogModel } from "./types.ts";

export const LOOKS: Record<string, { icon: IconName; tone: Tone }> = {
	chat: { icon: "chat", tone: "sky" },
	light: { icon: "bolt", tone: "lemon" },
	vision: { icon: "eye", tone: "mint" },
	embedding: { icon: "search", tone: "lilac" },
	image: { icon: "paint", tone: "peach" },
	speech: { icon: "mic", tone: "pink" },
	song: { icon: "song", tone: "lilac" },
	cover: { icon: "persona", tone: "lemon" },
	hearing: { icon: "hearing", tone: "sky" },
};

/** 每项任务适合用途是哪些的模型，没有列出的任务用对话模型 */
export const FITS: Record<string, Use[]> = {
	embedding: ["embedding"],
	image: ["image"],
	speech: ["speech", "voice"],
	song: ["song"],
	cover: ["cover"],
	hearing: ["hearing", "voice"],
};

export const USES: Record<CatalogModel["use"], string> = {
	chat: "对话",
	embedding: "内容检索",
	image: "画图",
	speech: "说话",
	song: "唱歌",
	cover: "翻唱",
	hearing: "听语音",
	voice: "语音",
	other: "其他",
};

/** 还没有模型可用的任务。看图可以用能看图的对话模型，翻唱要另外运行服务，没有也不算缺 */
export function missingTasks({ tasks, models, routes }: ModelConfig) {
	const chosen = (task: string) => models.filter((m) => routes[task]?.includes(m.id));
	return tasks.filter(({ id, fallback }) => {
		if (id === "cover" || chosen(id).length > 0) return false;
		const spare = chosen(fallback ?? "");
		return id === "vision" ? !spare.some((m) => m.vision) : spare.length === 0;
	});
}

export type Tests = Record<string, { ok: boolean; text: string }>;

/** 画图按张、唱歌按首收费，测试时不会真的去做 */
export const tested = (task: Pick<Task, "id">) => task.id !== "image" && task.id !== "song";

const THOUGHTS = {
	shown: "看得到思考的内容",
	hidden: "思考过，但服务商没有给出内容，聊天里只看得到用时",
	none: "这次没有思考",
};
export const passed = ({ reply, thinking }: Tested) => (thinking ? `${reply || "有回应"}（${THOUGHTS[thinking]}）` : reply);
