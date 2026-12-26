export const NO_PRICE = { price_input: 0, price_cached: 0, price_output: 0 };
export type Price = typeof NO_PRICE;
export const pickPrice = ({ price_input, price_cached, price_output }: Price): Price => ({
	price_input,
	price_cached,
	price_output,
});
