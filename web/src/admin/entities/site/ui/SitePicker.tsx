import { Choice } from "#admin/shared/ui/choice.tsx";
import { type Site, siteName } from "../model/types.ts";

/** 换一个网站的内容来看，只有一个网站时不显示 */
export const SitePicker = ({ sites, value, onPick }: { sites: Site[]; value: Site; onPick: (id: string) => void }) =>
	sites.length > 1 && (
		<div className="w-52 max-w-full">
			<Choice label="网站" value={value.id} onChange={onPick} options={sites.map((s) => ({ value: s.id, label: siteName(s) }))} />
		</div>
	);
