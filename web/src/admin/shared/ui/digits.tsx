import { cn } from "../lib/utils.ts";

const TEN = Array.from({ length: 10 }, (_, n) => n);

/** 会滚动的数字，字号由 className 决定。只给眼睛看，旁边要另外写出读屏用的文字 */
export const Digits = ({ value, className }: { value: string; className?: string }) => (
	<span aria-hidden="true" style={{ lineHeight: 1 }} className={cn("flex h-[1em] overflow-hidden", className)}>
		{/* 从个位数起编号，位数变多时原来的几位接着滚 */}
		{[...value].map((char, i) =>
			/\d/.test(char) ? (
				<span key={value.length - i} className="w-[0.62em] overflow-hidden text-center">
					<span
						className="flex flex-col transition-transform duration-700 ease-out-soft"
						style={{ transform: `translateY(${-char}em)` }}
					>
						{TEN.map((n) => (
							<span key={n} className="h-[1em] shrink-0">
								{n}
							</span>
						))}
					</span>
				</span>
			) : (
				<span key={value.length - i} className="w-[0.3em] text-center">
					{char}
				</span>
			),
		)}
	</span>
);
