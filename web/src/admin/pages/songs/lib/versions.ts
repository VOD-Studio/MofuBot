import type { Song } from "../model/types.ts";

const versions = () => ["原版", "抖音版", "副歌", "DJ 版", "伴奏版"];
/** 可以选的版本，用过的也列出来 */
export const versionsOf = (songs: Song[]) => [...new Set([...versions(), ...songs.map((s) => s.version).filter(Boolean)])];
