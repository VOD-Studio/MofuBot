-- 站长授权 MofuBot 使用的功能，以及最近一次申请，都是 JSON。没有申请过时 grant_request 为空。
ALTER TABLE sites ADD COLUMN grants TEXT NOT NULL DEFAULT '{}';
ALTER TABLE sites ADD COLUMN grant_request TEXT NOT NULL DEFAULT '';
