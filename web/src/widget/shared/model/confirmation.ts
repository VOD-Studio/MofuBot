/** 等待用户本人确认的操作，字段与接入协议一致 */
export interface Confirmation {
	id: string;
	title: string;
	summary?: string;
	details?: { label: string; value: string }[];
	danger?: boolean;
	expires_at: string;
}
