import type { UploadFile } from "../api/client.ts";

/** 把字节数写成易读的大小 */
export function formatSize(bytes: number): string {
	if (bytes < 1024) return `${bytes} B`;
	if (bytes < 1 << 20) return `${(bytes / 1024).toFixed(1)} KB`;
	return `${(bytes / (1 << 20)).toFixed(1)} MB`;
}

/** 读取本地文件并编码成协议使用的 data URL */
export function readFile(file: File, maxBytes: number): Promise<UploadFile> {
	if (file.size === 0) return Promise.reject(new Error("不能发送空文件"));
	if (file.size > maxBytes) return Promise.reject(new Error(`文件不能超过 ${formatSize(maxBytes)}`));
	return new Promise((resolve, reject) => {
		const reader = new FileReader();
		reader.onerror = () => reject(new Error("读取文件失败"));
		reader.onload = () => {
			let data = typeof reader.result === "string" ? reader.result : "";
			if (!data.startsWith("data:")) {
				reject(new Error("读取文件失败"));
				return;
			}
			// 浏览器对未知扩展名可能返回 data:;base64,...，补全为通用的二进制类型。
			if (data.startsWith("data:;base64,")) {
				data = `data:application/octet-stream;base64,${data.slice("data:;base64,".length)}`;
			}
			resolve({ name: file.name || "file", data, size: file.size });
		};
		reader.readAsDataURL(file);
	});
}
