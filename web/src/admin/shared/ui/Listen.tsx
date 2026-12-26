import { useState } from "react";
import { fileURL } from "../api/client.ts";
import { Button } from "./button.tsx";
import { Voice } from "./voice.tsx";

/** 试听。一份声音可能有几 MB，点了才下载 */
export function Listen({ path }: { path: string }) {
	const [src, setSrc] = useState("");
	return (
		// 换成播放器时高度不变
		<div className="grid min-h-19 items-center">
			{src ? (
				<Voice src={src} autoPlay />
			) : (
				<Button icon="song" onClick={async () => setSrc(await fileURL(path))}>
					听一听
				</Button>
			)}
		</div>
	);
}
