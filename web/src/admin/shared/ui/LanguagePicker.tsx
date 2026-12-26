import { LANGUAGES, switchLanguage, useLanguage } from "../i18n/i18n.ts";
import { report } from "./feedback.tsx";
import { Seg } from "./segment.tsx";

/** 界面的语言，每种都用它自己的文字写 */
export const LanguagePicker = ({ className }: { className?: string }) => (
	<div className={className}>
		<Seg
			label="语言"
			value={useLanguage()}
			items={LANGUAGES.map(({ value, label, short }) => [
				value,
				<span key={value} lang={value} title={label}>
					<span aria-hidden="true">{short}</span>
					<span className="sr-only">{label}</span>
				</span>,
			])}
			onChange={(value) => switchLanguage(value).catch(report)}
		/>
	</div>
);
