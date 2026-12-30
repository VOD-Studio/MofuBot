import assert from "node:assert/strict";
import test from "node:test";
import type { Package } from "../src/admin/entities/plugin/model/types.ts";
import { Cancelled, HttpError } from "../src/admin/shared/api/client.ts";
import { type ChunkUploadTransport, type UploadProgress, uploadPluginArchive } from "../src/admin/widgets/plugins/lib/upload.ts";

const dummyPack = {
	manifest: { id: "demo", name: "Demo", version: "1.0.0", protocol: 1 },
	capabilities: {},
	size: 0,
} as unknown as Package;

test("服务端支持并发分片时启用并发池并按真实字节汇报进度", async () => {
	const data = new Uint8Array(10 * 1024);
	for (let i = 0; i < data.length; i++) data[i] = i & 0xff;
	const file = new Blob([data]);

	let inFlight = 0;
	let maxInFlight = 0;
	const received = new Uint8Array(data.length);
	const stages: UploadProgress[] = [];

	const transport: ChunkUploadTransport = {
		createSession: async () => ({ id: "sess-1", chunk_size: 2048, parallel: true, concurrency: 3 }),
		putChunk: async (_id, offset, chunk, { onProgress }) => {
			inFlight++;
			maxInFlight = Math.max(maxInFlight, inFlight);
			onProgress(Math.floor(chunk.size / 2), chunk.size);
			await new Promise((r) => setTimeout(r, 10));
			const buf = new Uint8Array(await chunk.arrayBuffer());
			received.set(buf, offset);
			onProgress(chunk.size, chunk.size);
			inFlight--;
		},
		checkSession: async () => dummyPack,
		deleteSession: async () => undefined,
		fallbackCheck: async () => {
			throw new Error("should not fallback");
		},
	};

	const result = await uploadPluginArchive(file, {
		transport,
		retryDelaysMs: [1, 1],
		onProgress: (p) => stages.push({ ...p }),
	});

	assert.equal(result.uploadId, "sess-1");
	assert.equal(maxInFlight, 3);
	assert.deepEqual(received, data);
	assert.equal(stages.at(-1)?.phase, "checking");
	assert.equal(stages.at(-1)?.loaded, data.length);
	assert.equal(stages.at(-1)?.chunksDone, 5);
});

test("旧服务端未声明 parallel 时自动退化为顺序单流分片", async () => {
	const file = new Blob([new Uint8Array(6000)]);
	let inFlight = 0;
	let maxInFlight = 0;
	const offsets: number[] = [];

	const transport: ChunkUploadTransport = {
		createSession: async () => ({ id: "legacy-1", chunk_size: 2048 }),
		putChunk: async (_id, offset, chunk, { onProgress }) => {
			inFlight++;
			maxInFlight = Math.max(maxInFlight, inFlight);
			offsets.push(offset);
			await new Promise((r) => setTimeout(r, 5));
			onProgress(chunk.size, chunk.size);
			inFlight--;
		},
		checkSession: async () => dummyPack,
		deleteSession: async () => undefined,
		fallbackCheck: async () => dummyPack,
	};

	await uploadPluginArchive(file, { transport, retryDelaysMs: [1] });
	assert.equal(maxInFlight, 1);
	assert.deepEqual(offsets, [0, 2048, 4096]);
});

test("单片 408 超时与网络抖动自动退避重试，413 客户端错误立即失败并清理会话", async () => {
	const file = new Blob([new Uint8Array(4096)]);
	const attempts = new Map<number, number>();

	const flakyTransport: ChunkUploadTransport = {
		createSession: async () => ({ id: "retry-1", chunk_size: 2048, parallel: true, concurrency: 2 }),
		putChunk: async (_id, offset, chunk, { onProgress }) => {
			const count = (attempts.get(offset) ?? 0) + 1;
			attempts.set(offset, count);
			if (offset === 0 && count === 1) throw new HttpError("分片上传超时，请重试", 408);
			if (offset === 2048 && count === 1) throw new TypeError("network reset");
			onProgress(chunk.size, chunk.size);
		},
		checkSession: async () => dummyPack,
		deleteSession: async () => undefined,
		fallbackCheck: async () => dummyPack,
	};

	const ok = await uploadPluginArchive(file, { transport: flakyTransport, retryDelaysMs: [1, 1] });
	assert.equal(ok.uploadId, "retry-1");
	assert.equal(attempts.get(0), 2);
	assert.equal(attempts.get(2048), 2);

	let deleted = "";
	let putCalls = 0;
	const nonRetryableTransport: ChunkUploadTransport = {
		createSession: async () => ({ id: "bad-1", chunk_size: 2048, parallel: false }),
		putChunk: async () => {
			putCalls++;
			throw new HttpError("单个分片超过大小上限", 413);
		},
		checkSession: async () => dummyPack,
		deleteSession: async (id) => {
			deleted = id;
		},
		fallbackCheck: async () => dummyPack,
	};

	await assert.rejects(() => uploadPluginArchive(file, { transport: nonRetryableTransport, retryDelaysMs: [1, 1] }), HttpError);
	assert.equal(putCalls, 1);
	assert.equal(deleted, "bad-1");
});

test("取消上传立即中止活跃分片并清理服务端会话", async () => {
	const file = new Blob([new Uint8Array(6144)]);
	const controller = new AbortController();
	let abortedChunks = 0;
	let deleted = "";

	const transport: ChunkUploadTransport = {
		createSession: async () => ({ id: "cancel-1", chunk_size: 2048, parallel: true, concurrency: 3 }),
		putChunk: async (_id, _offset, _chunk, { signal }) =>
			new Promise((_resolve, reject) => {
				signal?.addEventListener(
					"abort",
					() => {
						abortedChunks++;
						reject(new Cancelled());
					},
					{ once: true },
				);
				if (abortedChunks === 0) setTimeout(() => controller.abort(), 10);
			}),
		checkSession: async () => dummyPack,
		deleteSession: async (id) => {
			deleted = id;
		},
		fallbackCheck: async () => dummyPack,
	};

	await assert.rejects(() => uploadPluginArchive(file, { signal: controller.signal, transport, retryDelaysMs: [1] }), Cancelled);
	assert.ok(abortedChunks >= 1);
	assert.equal(deleted, "cancel-1");
});
