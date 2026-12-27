/** 名称后面跟着小一号的版本 */
export const Titled = ({ name, version }: { name: string; version?: string }) => (
	<>
		{name} <span className="font-normal font-sans text-base text-mut">{version}</span>
	</>
);
