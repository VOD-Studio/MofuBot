-- 有新版时自己更新，换回旧版后关闭
ALTER TABLE plugins ADD COLUMN auto_update INTEGER NOT NULL DEFAULT 0;
-- 更新和版本列表里包括测试版
ALTER TABLE plugins ADD COLUMN beta INTEGER NOT NULL DEFAULT 0;
