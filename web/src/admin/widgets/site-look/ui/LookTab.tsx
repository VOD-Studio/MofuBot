import { useState } from "react";
import { personaOf } from "#admin/entities/persona/lib/library.ts";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import type { EditableTheme, Settings, Site } from "#admin/entities/site/model/types.ts";
import { amend, useData } from "#admin/shared/api/query.ts";
import { saveText } from "#admin/shared/lib/save.ts";
import { expand, WINDOW } from "#admin/shared/lib/stylesheet.ts";
import { useExpanded } from "#admin/shared/lib/useExpanded.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Colors, Row, Swatch } from "#admin/shared/ui/color.tsx";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Count, Percent } from "#admin/shared/ui/number.tsx";
import { Card, HeadActions } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { Styles } from "#admin/shared/ui/styles.tsx";
import { contrast, DEFAULT, type Palette, type Theme } from "#common/theme.ts";
import { parse, write } from "../lib/file.ts";
import { EXAMPLE, NAMES } from "../model/parts.ts";
import { applied, PRESETS, type Preset } from "../model/presets.ts";
import { Stage } from "./Stage.tsx";

/** 正文在底色上至少要有的对比度 */
const READABLE = 4.5;
const LABELS: Record<keyof Palette, string> = {
	background: "窗口底色",
	surface: "气泡和卡片",
	text: "文字",
	muted: "次要的文字",
	mine: "访客的气泡",
};

export function LookTab({ base, site }: { base: string; site: Site }) {
	const { widget: saved } = useData<Settings>(`${base}/settings`);
	const library = useData<PersonaLibrary>("personas");
	const robot = personaOf(library, library.on_duty[site.id]?.persona);
	const [draft, setDraft] = useState<{ color: string; theme: EditableTheme } | null>(null);
	const { color, theme } = draft ?? saved;
	const [tint, setTint] = useState<"light" | "dark">("light");
	const [device, setDevice] = useState<"desktop" | "phone">("desktop");
	const [view, setView] = useState<"open" | "closed">("open");
	const { style, error } = useExpanded(theme.css, saved.theme, WINDOW);

	const patch = (change: Partial<EditableTheme>) => setDraft({ color, theme: { ...theme, ...change } });
	const paint = (change: Partial<Palette>) => patch({ [tint]: { ...theme[tint], ...change } });
	const wear = (preset: Preset) => setDraft({ color: preset.color, theme: applied(theme, preset) });
	const choose = <K extends keyof Theme>(name: K) => ({
		value: theme[name],
		onChange: (value: Theme[K]) => patch({ [name]: value }),
	});
	const { text, surface, mine } = theme[tint];
	const faint = text !== "" && [surface, mine].some((back) => back !== "" && contrast(text, back) < READABLE);

	const save = async () => {
		// 不等预览，按现在写的重新展开，写错时说明原因，不保存
		const next = { ...theme, style: await expand(theme.css, WINDOW) };
		await amend<Settings>(`${base}/settings`, (now) => ({ ...now, widget: { ...now.widget, color, theme: next } }));
		setDraft(null);
	};
	const imported = async ([file]: File[]) => {
		if (!file) return;
		const next = parse(await file.text());
		setDraft(next);
		toast(next.theme.css.trim() ? "读到了，里面带着自定义 CSS，看过再保存" : "读到了，看看效果，满意再保存");
	};

	return (
		<>
			<HeadActions>
				<FileButton icon="upload" accept=".json,application/json" onFiles={imported}>
					导入
				</FileButton>
				<Button icon="download" onClick={() => saveText("mofubot-theme.json", write(color, theme))}>
					导出
				</Button>
			</HeadActions>
			<Columns className="lg:grid-cols-[minmax(0,1fr)_minmax(0,24rem)] xl:grid-cols-[minmax(0,1fr)_minmax(0,32.5rem)]">
				<Column label="外观的设置" className="gap-9">
					<Card title="风格" help="选一套再慢慢改。自己写的样式会留着。">
						<ul className="grid grid-cols-[repeat(auto-fill,minmax(6.5rem,1fr))] gap-3">
							{Object.entries(PRESETS).map(([id, preset]) => (
								<li key={id}>
									<button
										type="button"
										aria-pressed={same(theme, color, preset)}
										onClick={() => wear(preset)}
										className="flex w-full flex-col items-center gap-2 rounded-[24px] bg-off px-2 py-3 transition-colors hover:bg-lilac aria-pressed:bg-lemon"
									>
										<Sample preset={preset} />
										{preset.label}
									</button>
								</li>
							))}
						</ul>
					</Card>
					<Card title="颜色" className="gap-2">
						<Colors value={color} onChange={(next) => setDraft({ color: next, theme })} />
						<Check
							label="按原样使用主题色"
							help="关着时会把深色调浅，好让按钮上的深色字看得清。打开后颜色不变，字的深浅自动挑。"
							{...choose("exact")}
						/>
						<div className="flex min-h-13 flex-wrap items-center justify-between gap-3">
							<span>分别调整</span>
							<Seg
								label="调整哪一套颜色"
								value={tint}
								onChange={setTint}
								items={[
									["light", "浅色"],
									["dark", "深色"],
								]}
							/>
						</div>
						{(Object.keys(LABELS) as (keyof Palette)[]).map((name) => (
							<Swatch key={name} label={LABELS[name]} value={theme[tint][name]} onChange={(value) => paint({ [name]: value })} />
						))}
						{/* 一直占着一行，出现时下面不动 */}
						<div role="status" className="min-h-5">
							{faint && <Hint>文字和底色太接近，有些人会看不清。</Hint>}
						</div>
					</Card>
					<Card title="形状" className="gap-2">
						<Count label="窗口圆角" unit="px" zero="直角" step={2} max={40} {...choose("radius")} />
						<Percent
							label="气泡和按钮的圆角"
							value={Math.min(1, theme.round / 100)}
							onChange={(value) => patch({ round: Math.round(value * 100) })}
						/>
						<Row label="气泡">
							<Seg
								label="气泡的样子"
								{...choose("bubble")}
								items={[
									["tail", "带小尾巴"],
									["round", "四角一样"],
								]}
							/>
						</Row>
						<Row label="卡片">
							<Seg
								label="气泡和卡片的边缘"
								{...choose("surface")}
								items={[
									["shadow", "影子"],
									["flat", "扁平"],
									["line", "描边"],
								]}
							/>
						</Row>
						<Row label="背景">
							<Seg
								label="窗口的背景"
								{...choose("pattern")}
								items={[
									["dots", "圆点"],
									["plain", "纯色"],
									["grid", "格子"],
									["glow", "晕染"],
								]}
							/>
						</Row>
					</Card>
					<Card title="细节" className="gap-2">
						<Row label="字体">
							<Seg
								label="窗口的字体"
								{...choose("font")}
								items={[
									["system", "系统"],
									["page", "跟随网页"],
									["serif", "宋体"],
									["round", "圆体"],
									["mono", "等宽"],
								]}
							/>
						</Row>
						<Row label="图标">
							<Seg
								label="图标的样子"
								{...choose("icons")}
								items={[
									["sticker", "彩色贴纸"],
									["line", "单色线条"],
								]}
							/>
						</Row>
						<Row label="动画">
							<Seg
								label="动画的多少"
								{...choose("motion")}
								items={[
									["lively", "活泼"],
									["calm", "平稳"],
									["off", "关掉"],
								]}
							/>
						</Row>
					</Card>
					<Card title="自己写样式">
						<Styles
							value={theme.css}
							error={error}
							help="用部位的名称选中要改的地方，会盖过上面的设置。能写普通的 CSS，也能用 @apply 写 Tailwind 的类。图片只能用网站自己的相对地址或 data: 图片。确认操作的卡片改不了，它出现的时候这里的样式会先停用。"
							example={EXAMPLE}
							parts={NAMES}
							onChange={(css) => patch({ css })}
						/>
					</Card>
					<SaveBar dirty={draft !== null} onSave={save} />
				</Column>
				<Column label="预览" className="gap-4 max-lg:order-first">
					<div className="flex flex-wrap justify-center gap-2.5">
						<Seg
							label="预览的明暗"
							value={tint}
							onChange={setTint}
							items={[
								["light", "浅色"],
								["dark", "深色"],
							]}
						/>
						<Seg
							label="预览的大小"
							value={device}
							onChange={setDevice}
							items={[
								["desktop", "电脑"],
								["phone", "手机"],
							]}
						/>
						<Seg
							label="预览展开还是收起"
							value={view}
							onChange={setView}
							items={[
								["open", "展开"],
								["closed", "收起"],
							]}
						/>
					</div>
					<Stage
						device={device}
						color={color}
						position={saved.position}
						theme={{ ...theme, style }}
						dark={tint === "dark"}
						open={view === "open"}
						name={robot.name}
						avatar={robot.avatar ?? ""}
					/>
				</Column>
			</Columns>
		</>
	);
}

/** 除了自己写的样式都一样 */
function same(theme: Theme, color: string, preset: Preset) {
	const plain = applied({ ...DEFAULT }, preset);
	return (
		color === preset.color &&
		(Object.keys(DEFAULT) as (keyof Theme)[]).every(
			(name) => name === "style" || JSON.stringify(theme[name]) === JSON.stringify(plain[name]),
		)
	);
}

/** 一小块气泡，看得出颜色、圆角和有没有描边 */
function Sample({ preset: { color, theme } }: { preset: Preset }) {
	const { light, round, surface } = { ...DEFAULT, ...theme };
	const tail = surface === "line" ? "inset 0 0 0 1px #0003" : undefined;
	return (
		<span
			aria-hidden="true"
			className="flex h-14 w-full flex-col justify-center gap-1.5 overflow-hidden rounded-2xl px-3"
			style={{ background: light.background || `color-mix(in srgb, ${color} 20%, #fff)` }}
		>
			<i className="h-3.5 w-3/5" style={{ borderRadius: round / 14, background: light.surface || "#fff", boxShadow: tail }} />
			<i className={cn("ml-auto h-3.5 w-1/2")} style={{ borderRadius: round / 14, background: color }} />
		</span>
	);
}
