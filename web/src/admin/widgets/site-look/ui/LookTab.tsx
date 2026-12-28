import { type ReactNode, useEffect, useState } from "react";
import { personaOf } from "#admin/entities/persona/lib/library.ts";
import type { PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import type { EditableTheme, Settings, Site } from "#admin/entities/site/model/types.ts";
import { amend, useData } from "#admin/shared/api/query.ts";
import { expand } from "#admin/shared/lib/stylesheet.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Check } from "#admin/shared/ui/field.tsx";
import { Count, Percent } from "#admin/shared/ui/number.tsx";
import { Card, HeadActions } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { contrast, DEFAULT, PARTS, type Palette, type Theme } from "#common/theme.ts";
import { parse, write } from "../lib/file.ts";
import { applied, PRESETS, type Preset } from "../model/presets.ts";
import { Colors, Swatch } from "./Colors.tsx";
import { Stage } from "./Stage.tsx";
import { Styles } from "./Styles.tsx";

/** 正文在底色上至少要有的对比度 */
const READABLE = 4.5;
const LABELS: Record<keyof Palette, string> = {
	background: "窗口底色",
	surface: "气泡和卡片",
	text: "文字",
	muted: "次要的文字",
	mine: "访客的气泡",
};

/** 停下来不打字之后才展开，写到一半的内容不急着报错。没改过时用保存的，不必下载 Tailwind */
function useStyle(css: string, saved: { css: string; style: string }) {
	const [state, setState] = useState({ style: saved.style, error: "" });
	const kept = css === saved.css;
	useEffect(() => {
		if (kept) return setState({ style: saved.style, error: "" });
		let gone = false;
		const timer = setTimeout(async () => {
			try {
				const style = await expand(css, PARTS);
				if (!gone) setState({ style, error: "" });
			} catch (error) {
				// 预览留着上一次写对的样子
				if (!gone) setState((now) => ({ ...now, error: error instanceof Error ? error.message : String(error) }));
			}
		}, 400);
		return () => {
			gone = true;
			clearTimeout(timer);
		};
	}, [css, kept, saved.style]);
	return state;
}

export function LookTab({ base, site }: { base: string; site: Site }) {
	const { widget: saved } = useData<Settings>(`${base}/settings`);
	const library = useData<PersonaLibrary>("personas");
	const robot = personaOf(library, library.on_duty[site.id]?.persona);
	const [draft, setDraft] = useState<{ color: string; theme: EditableTheme } | null>(null);
	const { color, theme } = draft ?? saved;
	const [tint, setTint] = useState<"light" | "dark">("light");
	const [device, setDevice] = useState<"desktop" | "phone">("desktop");
	const [view, setView] = useState<"open" | "closed">("open");
	const { style, error } = useStyle(theme.css, saved.theme);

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
		const next = { ...theme, style: await expand(theme.css, PARTS) };
		await amend<Settings>(`${base}/settings`, (now) => ({ ...now, widget: { ...now.widget, color, theme: next } }));
		setDraft(null);
	};
	const exported = () => {
		const link = document.createElement("a");
		link.href = URL.createObjectURL(new Blob([write(color, theme)], { type: "application/json" }));
		link.download = "mofubot-theme.json";
		link.click();
		setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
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
				<Button icon="download" onClick={exported}>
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
						<Styles value={theme.css} error={error} onChange={(css) => patch({ css })} />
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

const Row = ({ label, children }: { label: string; children: ReactNode }) => (
	<div className="flex min-h-14 flex-wrap items-center justify-between gap-x-3 gap-y-1.5">
		<span>{label}</span>
		{children}
	</div>
);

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
