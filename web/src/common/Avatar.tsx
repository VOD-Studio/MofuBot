import { FACE } from "./face.ts";

/** 默认头像：一团毛茸茸的小动物，颜色跟随主题色 */
export function Avatar({ src, name, part }: { src?: string; name: string; part?: string }) {
	if (src) return <img class="avatar" part={part} src={src} alt={name} />;
	return (
		<svg class="avatar" part={part} viewBox="0 0 64 64" role="img" aria-label={name} dangerouslySetInnerHTML={{ __html: FACE }} />
	);
}
