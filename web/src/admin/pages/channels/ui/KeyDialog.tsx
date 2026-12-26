import { Copyable } from "#admin/shared/ui/copy.tsx";
import { Dialog } from "#admin/shared/ui/dialog.tsx";
import { Hint } from "#admin/shared/ui/display.tsx";

/** 刚生成的对外接口密钥，只显示一次 */
export const KeyDialog = ({ name, value, onClose }: { name: string; value: string; onClose: () => void }) => (
	<Dialog title={name} onClose={onClose}>
		<Hint>密钥只显示这一次。程序带着它向 /v1/platform/chat 转交消息，从 /v1/platform/events 领取要说的话。</Hint>
		<Copyable text={value} label="复制密钥" />
	</Dialog>
);
