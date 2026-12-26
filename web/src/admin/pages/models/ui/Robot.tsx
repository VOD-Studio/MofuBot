import { cn } from "#admin/shared/lib/utils.ts";

const CHEEKS =
	'<ellipse cx="21" cy="38.4" rx="2.8" ry="1.8" fill="#ff8fae" stroke="none"/><ellipse cx="43" cy="38.4" rx="2.8" ry="1.8" fill="#ff8fae" stroke="none"/>';
const SMILE = '<path d="M29 37q1.5 2.2 3 0q1.5 2.2 3 0" stroke-width="2.2"/>';
const dots = (y: number, r = 2.4) =>
	`<circle cx="25" cy="${y}" r="${r}" fill="#43355f" stroke="none"/><circle cx="39" cy="${y}" r="${r}" fill="#43355f" stroke="none"/>`;
const star = (x: number, y: number, r: number, fill: string, line = 0) =>
	`<path d="M${x} ${y - r}l${r * 0.3} ${r * 0.7} ${r * 0.7} ${r * 0.3}-${r * 0.7} ${r * 0.3}-${r * 0.3} ${r * 0.7}-${r * 0.3}-${r * 0.7}-${r * 0.7}-${r * 0.3} ${r * 0.7}-${r * 0.3}Z" fill="${fill}" ${line ? `stroke-width="${line}"` : 'stroke="none"'}/>`;

/** 机器人的表情，由 LEVELS 的 face 指定 */
const FACES = [
	`<path d="M21.5 32.500q3.5 3 7 0M35.5 32.500q3.5 3 7 0" stroke-width="2.4"/><path d="M30 38.500h4" stroke-width="2.2"/><g class="snore"><path d="M50 1h6l-6 7h6" stroke-width="2.6"/><path d="M60-7h4l-4 5h4" stroke-width="2.2"/></g>`,
	`${dots(33)}${SMILE}`,
	`${dots(30.5)}<circle cx="32" cy="38.5" r="1.8" stroke-width="2"/>`,
	`<path d="M21 28.500l6 1.800M43 28.500l-6 1.8" stroke-width="2.4"/>${dots(33.6, 2.7)}<path d="M29.5 39h5" stroke-width="2.2"/><path d="M22-1l-4-3M42-1l4-3" stroke="#ff7fa2" stroke-width="2.8"/>`,
	`${star(25, 33, 5.6, "#43355f")}${star(39, 33, 5.6, "#43355f")}<path d="M28.5 38.200q3.5 4.5 7 0Z" fill="#ff8fae" stroke-width="2"/>${star(4, 10, 7, "#ffe070", 2.4)}${star(60, 8, 8.5, "#ffe070", 2.4)}`,
];

export function Robot({ level }: { level: number }) {
	return (
		<svg
			key={level}
			aria-hidden="true"
			className={cn("sticker-img block size-14 overflow-visible", level === FACES.length - 1 ? "buzz" : "boing")}
			viewBox="-5 -5 74 74"
			strokeLinecap="round"
			strokeLinejoin="round"
			stroke="#43355f"
			strokeWidth={3}
			fill="none"
			dangerouslySetInnerHTML={{
				__html: `<path d="M32 14V7"/><circle cx="32" cy="6" r="${3.4 + level * 0.5}" fill="${level > 0 ? "#ffe070" : "#f5f2fa"}"/><path d="M8 31Q3 31 3 36T8 42ZM56 31Q61 31 61 36T56 42Z" fill="#fff"/><path d="M19 14H45Q56 14 56 25V43Q56 54 45 54H19Q8 54 8 43V25Q8 14 19 14Z" fill="var(--level)"/><path d="M21 22H43Q50 22 50 29V39Q50 46 43 46H21Q14 46 14 39V29Q14 22 21 22Z" fill="#fff" stroke-width="2.6"/>${CHEEKS}${FACES[level]}`,
			}}
		/>
	);
}
