declare module "subset-font" {
	/** 只保留 text 里的字 */
	export default function subset(font: Uint8Array, text: string, options: { targetFormat: "woff2" }): Promise<Uint8Array>;
}
