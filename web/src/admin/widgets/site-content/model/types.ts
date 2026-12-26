/** 管理员补充的资料，列表里没有 body */
export interface AddedDocument {
	id: string;
	title: string;
	body?: string;
	url: string;
	updated_at: string;
}
