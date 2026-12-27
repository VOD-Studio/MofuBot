-- 管理员给了哪些可选的权限，必需的不在这里
ALTER TABLE plugins ADD COLUMN granted TEXT NOT NULL DEFAULT '[]';
