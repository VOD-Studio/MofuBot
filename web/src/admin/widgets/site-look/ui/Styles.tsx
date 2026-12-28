import { useRef } from "react";
import { Hint, Problem } from "#admin/shared/ui/display.tsx";
import { Advanced, Area, Field } from "#admin/shared/ui/field.tsx";
import { PARTS } from "#common/theme.ts";

const EXAMPLE = `::part(bubble) {
  @apply rounded-lg shadow-md;
}
::part(bubble-user) {
  background: #dbeafe;
}`;

const NAMES: Record<(typeof PARTS)[number], string> = {
	launcher: "角落的按钮",
	window: "整个窗口",
	header: "标题栏",
	avatar: "头像",
	name: "名字",
	status: "名字下面的状态",
	"icon-button": "图标按钮",
	menu: "弹出的菜单",
	messages: "对话区",
	bubble: "所有气泡",
	"bubble-bot": "机器人的气泡",
	"bubble-user": "访客的气泡",
	suggestion: "开场的建议",
	process: "思考和查找的过程",
	source: "引用的内容",
	picture: "图片",
	sticker: "表情",
	file: "文件",
	composer: "底部的输入栏",
	input: "输入的文字",
	send: "发送按钮",
	notice: "提示",
	"list-item": "历史和记忆里的一行",
};

/** 站长自己写的 CSS，可以用 Tailwind */
export function Styles({ value, error, onChange }: { value: string; error: string; onChange: (value: string) => void }) {
	const box = useRef<HTMLDivElement>(null);
	const add = (part: string) => {
		const rule = `::part(${part}) {\n  \n}\n`;
		const before = value && !value.endsWith("\n") ? `${value}\n` : value;
		onChange(before + rule);
		// 等内容写进去之后把光标放进括号里
		requestAnimationFrame(() => {
			const area = box.current?.querySelector("textarea");
			area?.focus();
			area?.setSelectionRange(before.length + rule.length - 3, before.length + rule.length - 3);
		});
	};
	return (
		<div ref={box} className="flex flex-col gap-4">
			<Field
				label="样式"
				help="用部位的名称选中要改的地方，会盖过上面的设置。能写普通的 CSS，也能用 @apply 写 Tailwind 的类。图片只能用网站自己的相对地址或 data: 图片。确认操作的卡片改不了，它出现的时候这里的样式会先停用。"
			>
				<div className="font-mono text-[13px] [&_textarea]:font-mono [&_textarea]:text-[13px]/relaxed">
					<Area value={value} onChange={onChange} rows={8} placeholder={EXAMPLE} />
				</div>
			</Field>
			{/* 留出一行，报错出现时下面不动 */}
			<div role="status" className="min-h-5">
				{error && <Problem>{error}</Problem>}
			</div>
			<Advanced title="能改的部位">
				<Hint>点一下，加进上面的样式里。</Hint>
				<ul className="flex flex-wrap gap-2">
					{PARTS.map((part) => (
						<li key={part}>
							<button
								type="button"
								onClick={() => add(part)}
								className="flex min-h-11 flex-col items-start justify-center rounded-2xl bg-paper px-3.5 py-1.5 text-left transition-colors hover:bg-lilac"
							>
								<span className="text-sm">{NAMES[part]}</span>
								<code className="text-mut text-xs">{part}</code>
							</button>
						</li>
					))}
				</ul>
			</Advanced>
		</div>
	);
}
