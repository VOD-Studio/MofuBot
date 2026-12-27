-- 聊天室里的代办可以由别人决定，例如另一个网站的站长。空表示提出要求的人本人。
ALTER TABLE call_log ADD COLUMN approver TEXT NOT NULL DEFAULT '';
