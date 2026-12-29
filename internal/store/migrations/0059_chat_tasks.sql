-- 聊天室事件触发的自动守护任务（如被禁言自动解禁、被踢自动重新邀请）。
CREATE TABLE chat_tasks (
  id              TEXT PRIMARY KEY,
  site_id         TEXT NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
  creator_user_id TEXT NOT NULL,
  dm_room_id      TEXT NOT NULL,
  room_id         TEXT NOT NULL,
  room_name       TEXT NOT NULL DEFAULT '',
  peer            TEXT NOT NULL DEFAULT '',
  target_user_id  TEXT NOT NULL,
  target_name     TEXT NOT NULL DEFAULT '',
  triggers_json   TEXT NOT NULL,
  enabled         INTEGER NOT NULL DEFAULT 1,
  created_at      INTEGER NOT NULL,
  updated_at      INTEGER NOT NULL
) STRICT;

CREATE INDEX idx_chat_tasks_site_creator ON chat_tasks (site_id, creator_user_id, created_at DESC);
CREATE INDEX idx_chat_tasks_site_target ON chat_tasks (site_id, target_user_id, enabled);
