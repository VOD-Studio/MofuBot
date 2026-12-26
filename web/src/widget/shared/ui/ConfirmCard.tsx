import type { ComponentChildren } from "preact";
import { useState } from "preact/hooks";
import type { Confirmation } from "../model/confirmation.ts";

interface Props {
	value: Confirmation;
	sending?: boolean;
	error?: string;
	/** 已经有结果或轮不到这个人决定时，代替按钮显示的话 */
	note?: ComponentChildren;
	decide: (approve: boolean) => void;
}

/** 请用户本人点头的卡片，聊天窗口和 `<mofubot-confirm>` 共用 */
export function ConfirmCard({ value, sending = false, error, note, decide }: Props) {
	const [answer, setAnswer] = useState<boolean>();
	const choose = (approve: boolean) => {
		setAnswer(approve);
		decide(approve);
	};
	return (
		<section class={`confirm ${value.danger ? "danger" : ""}`} aria-label={value.title}>
			<span class="tape" aria-hidden="true" />
			<h3>{value.title}</h3>
			{value.summary && <p>{value.summary}</p>}
			{value.details && value.details.length > 0 && (
				<dl>{value.details.map((d) => [<dt key={`${d.label}-t`}>{d.label}</dt>, <dd key={`${d.label}-d`}>{d.value}</dd>])}</dl>
			)}
			{error && (
				<p class="error-text" role="alert">
					{error}
				</p>
			)}
			{note ? (
				<p class="note" role="status">
					{note}
				</p>
			) : (
				<div class="buttons">
					<button type="button" class="button main" disabled={sending} onClick={() => choose(true)}>
						{sending && answer ? <span class="spinner" /> : "确认"}
					</button>
					<button type="button" class="button" disabled={sending} onClick={() => choose(false)}>
						{sending && answer === false ? <span class="spinner" /> : "取消"}
					</button>
				</div>
			)}
		</section>
	);
}
