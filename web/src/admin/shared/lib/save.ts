/** 让浏览器把一段文字存成文件 */
export function saveText(name: string, text: string, type = "application/json") {
	const link = document.createElement("a");
	link.href = URL.createObjectURL(new Blob([text], { type }));
	link.download = name;
	link.click();
	setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
}
