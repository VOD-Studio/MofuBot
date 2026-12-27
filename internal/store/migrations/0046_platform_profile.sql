-- 平台上的名字、头像和简介是否跟着机器人：on、off，空表示连上后再决定。已有的账号不改动
ALTER TABLE platforms ADD COLUMN profile TEXT NOT NULL DEFAULT 'off';
-- 不放进命令菜单的命令，JSON 数组
ALTER TABLE platforms ADD COLUMN hidden TEXT NOT NULL DEFAULT '[]';
-- 绑定的人在网站上的名字，以及在平台上的用户名
ALTER TABLE platform_links ADD COLUMN owner_name TEXT NOT NULL DEFAULT '';
ALTER TABLE platform_links ADD COLUMN handle TEXT NOT NULL DEFAULT '';
