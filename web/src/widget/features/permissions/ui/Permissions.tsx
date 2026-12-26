import { useEffect, useRef, useState } from "preact/hooks";
import { type Answer, call, type Granted } from "../api/permissions.ts";

const messageOf = (error: unknown) => (error instanceof Error ? error.message : String(error));

/** 站长的授权页面：答复申请，逐项或全部授权，随时收回 */
export function Permissions({ src, changed }: { src: string; changed: (granted: Granted) => void }) {
	const [value, setValue] = useState<Granted>();
	const [error, setError] = useState("");
	/** 正在保存的是哪一处，同一时间只保存一处，后来的不会盖掉前面的 */
	const [saving, setSaving] = useState("");
	const [skipped, setSkipped] = useState<ReadonlySet<string>>(new Set());
	const latest = useRef(src);
	latest.current = src;

	const load = async (answer?: Answer) => {
		setError("");
		try {
			const next = await call(src, answer);
			if (latest.current !== src) return;
			setValue(next);
			if (answer) changed(next);
		} catch (e) {
			if (latest.current === src) setError(messageOf(e));
		}
	};
	useEffect(() => {
		setValue(undefined);
		setSkipped(new Set());
		void load();
	}, [src]);

	if (!value)
		return error ? (
			<div class="reading">
				<p class="error-text" role="alert">
					{error}
				</p>
				<button type="button" class="button" onClick={() => void load()}>
					再试一次
				</button>
			</div>
		) : (
			<div class="reading" role="status">
				<span class="spinner" />
				正在读取
			</div>
		);

	const { available, request } = value;
	const all = Boolean(value.all);
	const on = new Set(all ? available.map((f) => f.name) : value.functions);
	const save = async (key: string, answer: Answer) => {
		setSaving(key);
		await load(answer);
		setSaving("");
	};
	const toggle = (name: string, allowed: boolean) => {
		const next = new Set(on);
		if (allowed) next.add(name);
		else next.delete(name);
		return save(name, { all: false, functions: [...next] });
	};
	const wanted = available.filter((f) => request?.functions?.includes(f.name));
	const picked = wanted.filter((f) => !skipped.has(f.name)).map((f) => f.name);
	const answer = (approve: boolean) => {
		if (!request) return;
		const functions = approve ? [...new Set([...on, ...picked])] : [...on];
		void save(approve ? "approve" : "decline", {
			all: all || (approve && Boolean(request.all)),
			functions,
			answered: request.id,
		});
	};
	const groups = Map.groupBy(available, (f) => f.group ?? "");
	const busy = saving !== "";
	return (
		<div class="permissions" aria-busy={busy}>
			{request && (
				<section class="confirm request" aria-label="收到一份申请">
					<span class="tape" aria-hidden="true" />
					<h3>{request.all ? "想要全部权限" : `想要 ${wanted.length} 项权限`}</h3>
					{request.reason && <blockquote>{request.reason}</blockquote>}
					{request.all ? (
						<p>包括以后新增的功能。只想给一部分的话，先点“不同意”，再到下面逐项打开。</p>
					) : (
						<ul>
							{wanted.map((f) => (
								<li key={f.name}>
									<label class="pick">
										<input
											type="checkbox"
											checked={!skipped.has(f.name)}
											disabled={busy}
											onChange={(e) => {
												const next = new Set(skipped);
												if (e.currentTarget.checked) next.delete(f.name);
												else next.add(f.name);
												setSkipped(next);
											}}
										/>
										<span>{f.title || f.name}</span>
									</label>
								</li>
							))}
						</ul>
					)}
					<div class="buttons">
						<button
							type="button"
							class="button main"
							disabled={busy || (!request.all && picked.length === 0)}
							onClick={() => answer(true)}
						>
							{saving === "approve" ? <span class="spinner" /> : "同意"}
						</button>
						<button type="button" class="button" disabled={busy} onClick={() => answer(false)}>
							{saving === "decline" ? <span class="spinner" /> : "不同意"}
						</button>
					</div>
				</section>
			)}
			{error && (
				<p class="error-text" role="alert">
					{error}
				</p>
			)}
			{available.length === 0 ? (
				<p class="muted">网站还没有可以授权的功能。</p>
			) : (
				<>
					<Row
						title="全部允许"
						help="包括以后新增的功能。关掉后逐项选择。"
						class="whole"
						on={all}
						busy={saving === "all"}
						disabled={busy}
						change={(allowed) => save("all", { all: allowed, functions: allowed ? [...on] : [] })}
					/>
					{[...groups].map(([name, list]) => (
						<section key={name} class="group">
							{name && <h3>{name}</h3>}
							<ul>
								{list.map((f) => (
									<li key={f.name}>
										<Row
											title={f.title || f.name}
											help={f.description}
											asks={f.risk === "confirm"}
											on={on.has(f.name)}
											busy={saving === f.name}
											disabled={busy}
											change={(allowed) => toggle(f.name, allowed)}
										/>
									</li>
								))}
							</ul>
						</section>
					))}
					<p class="muted">MofuBot 用自己的账号做这些事，而且只听有相应权限的人的。随时可以收回，收回后马上生效。</p>
				</>
			)}
		</div>
	);
}

interface RowProps {
	title: string;
	help: string;
	/** 每次执行前还要本人确认 */
	asks?: boolean;
	class?: string;
	on: boolean;
	busy: boolean;
	disabled: boolean;
	change: (on: boolean) => Promise<void>;
}

/** 一个开关，整行都可以点 */
function Row({ title, help, asks, on, busy, disabled, change, class: look = "" }: RowProps) {
	// 保存时先显示改后的样子，没有保存成功会变回来
	const shown = on !== busy;
	return (
		<label class={`row ${look}`}>
			<span>
				<b>{title}</b>
				<small>{help}</small>
				{asks && <small class="asks">每次执行前，都要提出要求的人再确认一次</small>}
			</span>
			<input
				type="checkbox"
				role="switch"
				class={busy ? "toggle busy" : "toggle"}
				checked={shown}
				aria-checked={shown}
				disabled={disabled}
				onChange={(e) => void change(e.currentTarget.checked)}
			/>
		</label>
	);
}
