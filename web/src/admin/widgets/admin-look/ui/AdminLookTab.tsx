import { useEffect, useState } from "react";
import { change, useData } from "#admin/shared/api/query.ts";
import { plain } from "#admin/shared/lib/plain.ts";
import { saveText } from "#admin/shared/lib/save.ts";
import { expand } from "#admin/shared/lib/stylesheet.ts";
import { useExpanded } from "#admin/shared/lib/useExpanded.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Row, Swatch } from "#admin/shared/ui/color.tsx";
import { Copyable } from "#admin/shared/ui/copy.tsx";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { toast } from "#admin/shared/ui/feedback.tsx";
import { Percent } from "#admin/shared/ui/number.tsx";
import { Bar, Card } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { Seg } from "#admin/shared/ui/segment.tsx";
import { Styles } from "#admin/shared/ui/styles.tsx";
import { contrast } from "#common/theme.ts";
import { options as known, parse, write } from "../lib/file.ts";
import { ADMIN } from "../lib/place.ts";
import { BUILT_IN, written } from "../lib/tokens.ts";
import { reload, takeOff, tryOn } from "../lib/wear.ts";
import { PRESETS, type Preset } from "../model/presets.ts";
import { type AdminLook, type Colors, DEFAULT, LOOK, type Options } from "../model/types.ts";

/** 正文在底色上至少要有的对比度 */
const READABLE = 4.5;
const LABELS: Record<keyof Colors, string> = { page: "最底下的颜色", card: "卡片", ink: "文字", mut: "次要的文字" };
const PART_NAMES: Record<string, string> = {
	nav: "侧栏，手机上是底部的导航",
	page: "右边的整块内容",
	title: "页面的标题",
	tabs: "标题旁边的栏目",
	card: "一块内容",
	segment: "几选一的滑块",
	field: "输入框",
	button: "所有按钮",
	"button-primary": "主要的按钮",
	dialog: "弹窗",
};
const EXAMPLE = `::part(button-primary) {
  @apply rounded-full;
}
::part(nav) {
  @apply border-r-2 border-main;
}`;

/** 后台自己的外观。改的时候整个后台当场跟着变，这就是预览 */
export function AdminLookTab() {
	const saved = useData<AdminLook>(LOOK);
	const [draft, setDraft] = useState<{ options: Options; css: string } | null>(null);
	const { options, css } = draft ?? { options: known(saved.options), css: saved.css };
	const { style, error } = useExpanded(css, saved, ADMIN);
	const base = written(options);
	const editing = draft !== null;
	useEffect(() => {
		if (editing) tryOn(`${base}\n${style}`);
	}, [editing, base, style]);
	useEffect(() => takeOff, []);

	const patch = (change: Partial<Options>) => setDraft({ options: { ...options, ...change }, css });
	const choose = <K extends keyof Options>(name: K) => ({
		value: options[name],
		onChange: (value: Options[K]) => patch({ [name]: value }),
	});
	const palette = (tint: "light" | "dark") => {
		const at = tint === "light" ? 0 : 1;
		const colors = options[tint];
		const shown = (name: keyof Colors) => colors[name] || BUILT_IN[name][at];
		return (
			<div key={tint} className="flex min-w-0 flex-col">
				<h3 className="font-cute text-lg/8">{tint === "light" ? "浅色" : "深色"}</h3>
				{(Object.keys(LABELS) as (keyof Colors)[]).map((name) => (
					<Swatch
						key={name}
						label={LABELS[name]}
						value={colors[name]}
						onChange={(value) => patch({ [tint]: { ...colors, [name]: value } })}
					/>
				))}
				{/* 一直占着一行，出现时下面不动 */}
				<div role="status" className="min-h-5">
					{contrast(shown("ink"), shown("card")) < READABLE && <Hint>文字和底色太接近，有些人会看不清。</Hint>}
				</div>
			</div>
		);
	};

	const save = async () => {
		// 不等预览，按现在写的重新展开，写错时说明原因，不保存
		await change<AdminLook>("PUT", LOOK, { options, css, base, style: await expand(css, ADMIN) });
		await reload();
		setDraft(null);
	};
	return (
		<>
			{plain() && (
				<Card
					tone="lemon"
					title="正在用默认的样子"
					hint="改好并保存后，去掉地址里的 ?plain 就能看到效果。这里只有这个标签页是默认的，其他人看到的不变。"
				/>
			)}
			<Columns className="lg:grid-cols-2">
				<Column
					label="风格和颜色"
					className="gap-9"
					tools={
						<Bar>
							<FileButton
								icon="upload"
								accept=".json,application/json"
								onFiles={async ([file]) => {
									if (!file) return;
									const next = parse(await file.text());
									setDraft(next);
									toast(next.css.trim() ? "读到了，里面带着自定义 CSS，看过再保存" : "读到了，看看效果，满意再保存");
								}}
							>
								导入
							</FileButton>
							<Button icon="download" onClick={() => saveText("mofubot-admin-theme.json", write(options, css))}>
								导出
							</Button>
						</Bar>
					}
				>
					<Card title="风格" help="选了马上换上，保存之前只有你看得到。自己写的样式会留着。">
						<ul className="grid grid-cols-[repeat(auto-fill,minmax(6.5rem,1fr))] gap-3">
							{Object.entries(PRESETS).map(([id, preset]) => (
								<li key={id}>
									<button
										type="button"
										aria-pressed={JSON.stringify(options) === JSON.stringify(full(preset))}
										onClick={() => setDraft({ options: full(preset), css })}
										className="flex w-full flex-col items-center gap-2 rounded-[24px] bg-off px-2 py-3 transition-colors hover:bg-lilac aria-pressed:bg-lemon-deep"
									>
										<Sample options={full(preset)} />
										{preset.label}
									</button>
								</li>
							))}
						</ul>
					</Card>
					<Card title="颜色" className="gap-2">
						<Swatch label="主色" value={options.main} onChange={(main) => patch({ main })} />
						<Percent label="色块的浓淡" value={options.tone / 100} onChange={(v) => patch({ tone: Math.round(v * 100) })} />
						<div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2">
							{palette("light")}
							{palette("dark")}
						</div>
					</Card>
				</Column>
				<Column label="细节和样式" className="gap-9">
					<Card title="细节" className="gap-2">
						<Percent label="圆角" value={options.round / 100} onChange={(v) => patch({ round: Math.round(v * 100) })} />
						<Row label="字体">
							<Seg
								label="后台的字体"
								{...choose("font")}
								items={[
									["cute", "快乐体"],
									["system", "系统"],
									["serif", "宋体"],
									["mono", "等宽"],
								]}
							/>
						</Row>
						<Row label="背景">
							<Seg
								label="后台的背景"
								{...choose("pattern")}
								items={[
									["check", "格子布"],
									["plain", "纯色"],
								]}
							/>
						</Row>
						<Row label="按钮和卡片">
							<Seg
								label="按钮和卡片的厚度"
								{...choose("surface")}
								items={[
									["raised", "立体"],
									["flat", "扁平"],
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
							value={css}
							error={error}
							help="用部位的名称选中要改的地方，会盖过左边的设置。能写普通的 CSS，也能用 @apply 写 Tailwind 的类。只改后台，插件的应用只跟随颜色、字体和圆角。登录页也用这份样式，不登录就能读到，不要写不想公开的内容。"
							example={EXAMPLE}
							parts={PART_NAMES}
							onChange={(next) => setDraft({ options, css: next })}
						/>
						<Hint>写坏了先刷新页面，没保存的都会还原。已经保存的，用下面的地址打开后台，会是默认的样子。</Hint>
						<Copyable text={new URL("./?plain#/system/look", location.href).href} label="复制地址" />
					</Card>
					<SaveBar dirty={editing} onSave={save} />
				</Column>
			</Columns>
		</>
	);
}

const full = (preset: Preset): Options => ({ ...DEFAULT, ...preset.options });

/** 一小块卡片和按钮，看得出颜色和圆角 */
const Sample = ({ options: { light, main, round } }: { options: Options }) => (
	<span
		aria-hidden="true"
		className="flex h-14 w-full items-center justify-center overflow-hidden rounded-2xl"
		style={{ background: light.page || BUILT_IN.page[0] }}
	>
		<i
			className="flex h-8 w-3/4 items-center justify-end px-1.5"
			style={{ background: light.card || "#fff", borderRadius: round / 9 }}
		>
			<i className="h-4 w-1/2" style={{ background: main || "#ff9dbb", borderRadius: round / 14 }} />
		</i>
	</span>
);
