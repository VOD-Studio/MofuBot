export interface UsageRow {
	day: string;
	site: string;
	task: string;
	model: string;
	calls: number;
	/** 不含中途取消的 */
	errors: number;
	stopped: number;
	input: number;
	output: number;
	cached: number;
	cost: number;
	avg_ms: number;
}
/** 一个模型在一天里因为同一个原因失败的调用 */
export interface UsageFailure {
	day: string;
	model: string;
	error: string;
	count: number;
	/** 之后又成功过 */
	recovered: boolean;
}
export const USAGE_DAYS = 30;
/** 按浏览器的时区划分日期 */
export const USAGE = `usage?days=${USAGE_DAYS}&offset=${-new Date().getTimezoneOffset()}`;
