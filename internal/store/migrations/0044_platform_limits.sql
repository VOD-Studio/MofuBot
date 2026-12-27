-- 每个平台账号自己的规矩。day_messages 与 day_pictures 是每人每天的上限，0 表示不限。
ALTER TABLE platforms ADD COLUMN stickers INTEGER NOT NULL DEFAULT 1;
ALTER TABLE platforms ADD COLUMN remember INTEGER NOT NULL DEFAULT 1;
ALTER TABLE platforms ADD COLUMN day_messages INTEGER NOT NULL DEFAULT 0;
ALTER TABLE platforms ADD COLUMN day_pictures INTEGER NOT NULL DEFAULT 0;

-- 每个人当天用了多少，只留当天的。
CREATE TABLE platform_uses (
	platform_id TEXT NOT NULL REFERENCES platforms (id) ON DELETE CASCADE,
	person TEXT NOT NULL,
	kind TEXT NOT NULL,
	day TEXT NOT NULL,
	uses INTEGER NOT NULL,
	PRIMARY KEY (platform_id, person, kind)
) STRICT;
