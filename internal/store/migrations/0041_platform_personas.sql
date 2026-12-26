-- 平台账号可以有自己的人设，空表示跟着网站。persona_since 是换成它的时间，0 表示没有换过。
ALTER TABLE platforms ADD COLUMN persona_id TEXT NOT NULL DEFAULT '';
ALTER TABLE platforms ADD COLUMN persona_since INTEGER NOT NULL DEFAULT 0;
