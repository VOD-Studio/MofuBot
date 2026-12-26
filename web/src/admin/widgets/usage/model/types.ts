export interface UsageRow {
	day: string;
	/** 几点，只读一天时才分开，其余是 0 */
	hour: number;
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
export const SPANS = [1, 7, 30, 90];
export const USAGE_DAYS = 30;
/** 最近几天的用量，按浏览器的时区划分日期 */
export const usageOf = (days: number) => `usage?days=${days}&offset=${-new Date().getTimezoneOffset()}`;
export const USAGE = usageOf(USAGE_DAYS);
