import { VOICE_CHANCE } from "#admin/entities/persona/model/types.ts";
import { SaveBar } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";
import { Percent } from "#admin/shared/ui/number.tsx";
import { Card } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { SongsCard } from "#admin/widgets/songs/ui/SongsCard.tsx";
import { VoicesCard } from "#admin/widgets/voices/ui/VoicesCard.tsx";
import type { Editing } from "./RobotsPage.tsx";
import { Timbre } from "./Timbre.tsx";

export const Voice = ({ editing: { value, saved, dirty, onChange, onSave } }: { editing: Editing }) => (
	<Columns className="lg:grid-cols-2">
		<Column className="gap-6">
			<Timbre value={value} onChange={onChange} />
			<VoicesCard />
			<SaveBar dirty={dirty} onSave={onSave} />
		</Column>
		<Column className="gap-6">
			<SongsCard robot={saved?.id ?? ""} />
			<Card tone="sky" title="什么时候发语音">
				<Percent
					label="主动发语音"
					value={value.voice_chance ?? VOICE_CHANCE}
					onChange={(voice_chance) => onChange({ voice_chance })}
				/>
				<Hint>打招呼、道晚安、安慰人这类时候总会优先发语音，要给链接和代码时照常打字。0% 时只在别人要求时发。</Hint>
			</Card>
		</Column>
	</Columns>
);
