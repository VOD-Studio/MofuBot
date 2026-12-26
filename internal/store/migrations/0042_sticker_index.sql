-- 图片存在每行的中间，后面几列要读过整张图才拿得到。列表和清理只查这个索引，不碰图片。
CREATE INDEX stickers_listed ON stickers (status, created_at, id, mime, description, emotions, source, note, uses, used_at, length(data));
DROP INDEX stickers_status;
