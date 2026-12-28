import { useState } from "react";
import { everyone } from "#admin/entities/persona/lib/library.ts";
import type { Persona, PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { useData } from "#admin/shared/api/query.ts";
import { useAction } from "#admin/shared/ui/action.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Choice } from "#admin/shared/ui/choice.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint, Tag } from "#admin/shared/ui/display.tsx";
import { Area, Field, Text } from "#admin/shared/ui/field.tsx";
import { compare, scenarios, type Trial } from "../lib/trial.ts";

export function PersonaTrial({ site, persona, onClose }: { site: string; persona: Persona; onClose: () => void }) {
	const library = useData<PersonaLibrary>("personas");
	const others = everyone(library).filter((p) => p.id !== persona.id);
	const [first, setFirst] = useState(others[0]?.id ?? "");
	const [second, setSecond] = useState(others[1]?.id ?? "");
	const options = (except: string) => others.filter((p) => p.id !== except).map((p) => ({ value: p.id, label: p.name }));
	const questions = scenarios();
	const [index, setIndex] = useState(0);
	const question = questions[index] ?? questions[0];
	const [input, setInput] = useState<string>();
	const [extra, setExtra] = useState("");
	const text = input ?? question.text;
	const [trial, setTrial] = useState<Trial>();
	const [state, run] = useAction();
	const start = () => {
		void run(async () => {
			const cards = [persona, ...others.filter((p) => p.id === first || p.id === second)];
			if (cards.length !== (second ? 3 : 2)) throw new Error("请重新选择对照角色。");
			setTrial(await compare(site, cards, { ...question, text: text.trim() }, extra));
		});
	};
	const actions = trial ? (
		<Button onClick={() => setTrial(undefined)}>再选一题</Button>
	) : (
		<Button state={state} disabled={!text.trim()} onClick={start}>
			开始盲测
		</Button>
	);
	return (
		<Dialog title="同题盲测" onClose={onClose} actions={actions}>
			{trial ? (
				<>
					{question.previous && <Hint>上一句：{question.previous}</Hint>}
					<p className="wrap-anywhere whitespace-pre-wrap">{text}</p>
					<Answers trial={trial} />
				</>
			) : (
				<>
					<Hint>用正在编辑的{persona.name}和下面的角色试同一道题。不换在岗机器人，不发到群里。每个角色都会消耗模型额度。</Hint>
					<fieldset disabled={state === "busy"} className="flex min-w-0 flex-col gap-4">
						<div className="grid grid-cols-2 gap-3">
							<Field label="对照角色">
								<Choice value={first} onChange={setFirst} options={options(second)} />
							</Field>
							<Field label="再选一位">
								<Choice value={second} onChange={setSecond} options={[{ value: "", label: "只比两位" }, ...options(first)]} />
							</Field>
						</div>
						<Field label="试聊情境">
							<Choice
								value={String(index)}
								options={questions.map((q, i) => ({ value: String(i), label: q.label }))}
								onChange={(value) => {
									setIndex(Number(value));
									setInput(undefined);
								}}
							/>
						</Field>
						{question.previous && <Hint>上一句：{question.previous}</Hint>}
						<Field
							label={question.group ? "群友说的话" : "私聊说的话"}
							note={question.group ? "只看它会不会接话，揭晓后看理由。" : "先看打乱顺序的文字，揭晓后看原话。"}
						>
							<Area rows={2} value={text} onChange={setInput} />
						</Field>
						{!question.group && (
							<Field label="额外遮住的自称" help="名字和别名会自动遮住。其他自称可在这里填写，用逗号分隔。">
								<Text value={extra} onChange={setExtra} />
							</Field>
						)}
					</fieldset>
				</>
			)}
		</Dialog>
	);
}

function Answers({ trial }: { trial: Trial }) {
	const [guess, setGuess] = useState<number>();
	const revealed = guess !== undefined;
	return (
		<section aria-live="polite" className="flex flex-col gap-3">
			<h3 className="wrap-anywhere font-cute text-lg">
				{!revealed
					? `哪条是${trial.answers[trial.target]?.name}的？`
					: guess === -1
						? "揭晓身份"
						: guess === trial.target
							? "猜对了"
							: "这次没猜中"}
			</h3>
			{trial.answers.map((answer, i) => (
				<div key={i} className="flex min-w-0 flex-col gap-1.5 rounded-3xl bg-off px-4 py-3">
					<div className="flex items-center gap-2">
						<Tag>{String.fromCharCode(65 + i)}</Tag>
						{revealed && <strong className="wrap-anywhere">{answer.name}</strong>}
						{guess === i && <Tag>你选的</Tag>}
						{!revealed && (
							<Button className="ml-auto" onClick={() => setGuess(i)}>
								猜这条
							</Button>
						)}
					</div>
					<p className="wrap-anywhere whitespace-pre-wrap">{revealed ? answer.text : (answer.masked ?? answer.text)}</p>
					{revealed && answer.why && <Hint>{answer.why}</Hint>}
				</div>
			))}
			{!revealed && <Button onClick={() => setGuess(-1)}>直接揭晓</Button>}
		</section>
	);
}
