import type { Package } from "#admin/entities/plugin/model/types.ts";
import { api, Cancelled, HttpError, uploadBlob } from "#admin/shared/api/client.ts";

export interface UploadSession {
	id: string;
	chunk_size: number;
	parallel?: boolean;
	concurrency?: number;
}

export interface UploadProgress {
	phase: "uploading" | "checking";
	loaded: number;
	total: number;
	chunksDone: number;
	chunksTotal: number;
}

export interface ChunkUploadTransport {
	createSession: (size: number, signal?: AbortSignal) => Promise<UploadSession>;
	putChunk: (
		id: string,
		offset: number,
		chunk: Blob,
		options: { signal?: AbortSignal; stallTimeoutMs: number; onProgress: (loaded: number, total: number) => void },
	) => Promise<unknown>;
	checkSession: (id: string, signal?: AbortSignal) => Promise<Package>;
	deleteSession: (id: string) => Promise<unknown>;
	fallbackCheck: (
		file: Blob,
		options: { signal?: AbortSignal; stallTimeoutMs: number; onProgress: (loaded: number, total: number) => void },
	) => Promise<Package>;
}

const DEFAULT_CHUNK_SIZE = 512 * 1024;
const DEFAULT_CONCURRENCY = 3;
const MAX_CONCURRENCY = 4;
const CHUNK_STALL_TIMEOUT_MS = 25_000;
const FALLBACK_STALL_TIMEOUT_MS = 60_000;
const DEFAULT_RETRY_DELAYS_MS = [500, 1500, 3000];

const defaultTransport: ChunkUploadTransport = {
	createSession: (size, signal) => api<UploadSession>("POST", "plugin-uploads", { size }, { signal }),
	putChunk: (id, offset, chunk, options) => uploadBlob("PUT", `plugin-uploads/${id}?offset=${offset}`, chunk, options),
	checkSession: (id, signal) => api<Package>("POST", `plugin-uploads/${id}/check`, undefined, { signal }),
	deleteSession: (id) => api("DELETE", `plugin-uploads/${id}`),
	fallbackCheck: (file, options) => uploadBlob<Package>("POST", "plugins?check=1", file, options),
};

function isRetryable(error: unknown): boolean {
	if (error instanceof Cancelled) return false;
	if (error instanceof HttpError) {
		return error.status === 408 || error.status === 429 || error.status >= 500 || error.status === 0;
	}
	return true;
}

function waitAbortable(ms: number, signal?: AbortSignal): Promise<void> {
	if (ms <= 0) return Promise.resolve();
	return new Promise((resolve, reject) => {
		if (signal?.aborted) {
			reject(new Cancelled());
			return;
		}
		const onAbort = () => {
			clearTimeout(timer);
			reject(new Cancelled());
		};
		const timer = setTimeout(() => {
			signal?.removeEventListener("abort", onAbort);
			resolve();
		}, ms);
		signal?.addEventListener("abort", onAbort, { once: true });
	});
}

/**
 * 分片上传并校验插件安装包：
 * - 服务端支持并行写入时启用多并发分片池，突破高延迟/代理链路下的单连接瓶颈；
 * - 单片附带无进展超时看门狗与退避重试，避免连接静默挂死；
 * - 支持实时进度回调与用户随时取消（中止全部活跃请求并清理服务端暂存）。
 */
export async function uploadPluginArchive(
	file: Blob,
	options?: {
		signal?: AbortSignal;
		onProgress?: (progress: UploadProgress) => void;
		transport?: ChunkUploadTransport;
		retryDelaysMs?: number[];
	},
): Promise<{ pack: Package; uploadId?: string }> {
	const transport = options?.transport ?? defaultTransport;
	const retryDelays = options?.retryDelaysMs ?? DEFAULT_RETRY_DELAYS_MS;
	const outerSignal = options?.signal;
	const total = file.size;

	let session: UploadSession;
	try {
		session = await transport.createSession(total, outerSignal);
	} catch (error) {
		if (error instanceof HttpError && error.status === 404) {
			const pack = await transport.fallbackCheck(file, {
				signal: outerSignal,
				stallTimeoutMs: FALLBACK_STALL_TIMEOUT_MS,
				onProgress: (loaded) =>
					options?.onProgress?.({ phase: "uploading", loaded: Math.min(loaded, total), total, chunksDone: 0, chunksTotal: 1 }),
			});
			return { pack };
		}
		throw error;
	}

	const chunkSize = session.chunk_size > 0 ? session.chunk_size : DEFAULT_CHUNK_SIZE;
	const chunks: { index: number; offset: number; size: number }[] = [];
	for (let offset = 0, index = 0; offset < total; offset += chunkSize, index++) {
		chunks.push({ index, offset, size: Math.min(chunkSize, total - offset) });
	}
	const chunksTotal = chunks.length;
	const chunkLoaded = new Array<number>(chunksTotal).fill(0);
	let chunksDone = 0;

	const emit = (phase: UploadProgress["phase"]) => {
		const loaded =
			phase === "checking"
				? total
				: Math.min(
						total,
						chunkLoaded.reduce((sum, n) => sum + n, 0),
					);
		options?.onProgress?.({ phase, loaded, total, chunksDone, chunksTotal });
	};
	emit("uploading");

	// 任一分片彻底失败或外部取消时，联动中止所有并发 worker。
	const internal = new AbortController();
	const onOuterAbort = () => internal.abort();
	if (outerSignal?.aborted) internal.abort();
	else outerSignal?.addEventListener("abort", onOuterAbort, { once: true });

	const workers = session.parallel ? Math.max(1, Math.min(session.concurrency ?? DEFAULT_CONCURRENCY, MAX_CONCURRENCY)) : 1;
	let cursor = 0;

	try {
		const workerCount = Math.min(workers, chunksTotal);
		await Promise.all(
			Array.from({ length: workerCount }, async () => {
				while (true) {
					if (internal.signal.aborted) throw new Cancelled();
					const next = cursor++;
					const chunk = chunks[next];
					if (!chunk) return;
					const slice = file.slice(chunk.offset, chunk.offset + chunk.size);
					let lastError: unknown;
					for (let attempt = 0; attempt <= retryDelays.length; attempt++) {
						if (internal.signal.aborted) throw new Cancelled();
						chunkLoaded[chunk.index] = 0;
						emit("uploading");
						try {
							await transport.putChunk(session.id, chunk.offset, slice, {
								signal: internal.signal,
								stallTimeoutMs: CHUNK_STALL_TIMEOUT_MS,
								onProgress: (loaded) => {
									chunkLoaded[chunk.index] = Math.min(loaded, chunk.size);
									emit("uploading");
								},
							});
							chunkLoaded[chunk.index] = chunk.size;
							chunksDone++;
							emit("uploading");
							lastError = undefined;
							break;
						} catch (error) {
							chunkLoaded[chunk.index] = 0;
							emit("uploading");
							lastError = error;
							if (internal.signal.aborted || !isRetryable(error) || attempt === retryDelays.length) {
								break;
							}
							await waitAbortable(retryDelays[attempt] ?? 1000, internal.signal);
						}
					}
					if (lastError) {
						internal.abort();
						throw lastError;
					}
				}
			}),
		);
		if (internal.signal.aborted) throw new Cancelled();
		emit("checking");
		const pack = await transport.checkSession(session.id, internal.signal);
		return { pack, uploadId: session.id };
	} catch (error) {
		internal.abort();
		void transport.deleteSession(session.id).catch(() => undefined);
		throw outerSignal?.aborted ? new Cancelled() : error;
	} finally {
		outerSignal?.removeEventListener("abort", onOuterAbort);
	}
}
