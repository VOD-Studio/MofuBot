-- 聊天窗口消息附带的文件，跟随对话一起删除。
CREATE TABLE attachments (
	id               TEXT PRIMARY KEY,
	conversation_id  TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
	name             TEXT NOT NULL,
	mime             TEXT NOT NULL,
	data             BLOB NOT NULL,
	created_at       INTEGER NOT NULL
) STRICT;
CREATE INDEX attachments_conversation ON attachments (conversation_id);

-- 聊天室消息里文件的内容摘要或说明，供后续对话检索和回看。
ALTER TABLE chat_messages ADD COLUMN files TEXT NOT NULL DEFAULT '';
