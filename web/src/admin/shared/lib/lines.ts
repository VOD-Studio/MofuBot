/** 每行一项的列表 */
export const lines = {
	from: (value?: string[]) => (value ?? []).join("\n"),
	to: (value: string) => value.split("\n").filter((line) => line.trim()),
};
