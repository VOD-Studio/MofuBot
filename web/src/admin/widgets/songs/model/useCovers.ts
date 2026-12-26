import { useData } from "#admin/shared/api/query.ts";
import type { Covers } from "./types.ts";

export const useCovers = () => useData<Covers>("covers", ({ covers }) => covers.some((c) => c.state !== "failed") && 3_000);
