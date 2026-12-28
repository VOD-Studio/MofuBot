-- details 是平台给出的其他内容，写成 JSON：原文、用户名、附件、转发自谁等，供插件读取。没有时为空。
ALTER TABLE chat_messages ADD COLUMN details TEXT NOT NULL DEFAULT '';
