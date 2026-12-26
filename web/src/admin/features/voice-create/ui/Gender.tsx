import { Tag } from "#admin/shared/ui/display.tsx";

export const GENDERS = [
	{ value: "", label: "不标" },
	{ value: "female", label: "女声" },
	{ value: "male", label: "男声" },
	{ value: "neutral", label: "中性" },
];

export function Gender({ value }: { value?: string }) {
	if (!value) return null;
	return (
		<Tag tone={value === "female" ? "pink" : value === "male" ? "sky" : "off"}>
			{GENDERS.find((g) => g.value === value)?.label}
		</Tag>
	);
}
