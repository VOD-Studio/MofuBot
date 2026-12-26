import type { Persona, PersonaLibrary } from "#admin/entities/persona/model/types.ts";
import { Button, FileButton } from "#admin/shared/ui/button.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { report } from "#admin/shared/ui/feedback.tsx";
import { Face } from "#admin/shared/ui/icon.tsx";
import { pickTone, toneAt } from "#admin/shared/ui/tone.ts";
import { readCard } from "../lib/files.ts";
import { Idea } from "./Idea.tsx";

/** 加一个机器人：写一个新的、导入，或者从自带的里面挑 */
export function AddRobot({
	library,
	blank,
	onClose,
	onStart,
	onOpen,
}: {
	library: PersonaLibrary;
	blank: Persona;
	onClose: () => void;
	onStart: (draft: Persona) => Promise<unknown>;
	onOpen: (id: string) => Promise<unknown>;
}) {
	return (
		<Dialog title="加一个机器人" onClose={onClose}>
			<Idea label="写出来" onWritten={(next) => onStart({ ...blank, ...next })} />
			<div className="grid grid-cols-2 gap-2.5">
				<Button icon="edit" onClick={() => onStart(blank)}>
					自己写
				</Button>
				<FileButton
					icon="upload"
					accept=".json,.png,application/json,image/png"
					onFiles={async ([file]) => file && onStart(await readCard(file, blank))}
				>
					导入
				</FileButton>
			</div>
			<section className="flex flex-col gap-1">
				<h3 className="font-cute text-lg/6.5">从自带的里面挑</h3>
				<ul className="grid grid-cols-[repeat(auto-fill,minmax(6.5rem,1fr))] gap-3 pt-2.5">
					{[library.default, ...library.presets].map((p, i) => (
						<li key={p.id}>
							<button
								type="button"
								onClick={() => onOpen(p.id).catch(report)}
								className={`flex h-29 w-full flex-col items-center justify-center gap-1.5 rounded-[28px] px-2 ${pickTone(toneAt(i), false)}`}
							>
								<Face src={p.avatar} name={p.name} className="wiggle size-14" />
								<span className="max-w-full truncate font-cute text-base/6">{p.name}</span>
							</button>
						</li>
					))}
				</ul>
			</section>
		</Dialog>
	);
}
