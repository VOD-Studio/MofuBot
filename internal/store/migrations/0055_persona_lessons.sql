-- 教学命令的原文不留在聊天历史；指纹仅用于区分原样重送和修改。
ALTER TABLE chat_messages ADD COLUMN teaching_source TEXT NOT NULL DEFAULT '';

CREATE TABLE persona_lessons (
  id                 TEXT PRIMARY KEY,
  site_id            TEXT NOT NULL,
  room_id            TEXT NOT NULL,
  persona_id         TEXT NOT NULL,
  persona_name       TEXT NOT NULL,
  message_id         TEXT NOT NULL,
  source_fingerprint TEXT NOT NULL,
  scope              TEXT NOT NULL CHECK (scope IN ('room', 'persona')),
  content            TEXT NOT NULL,
  status             TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
  updated_at         INTEGER NOT NULL,
  UNIQUE (site_id, room_id, message_id),
  FOREIGN KEY (site_id, room_id) REFERENCES chat_rooms(site_id, id) ON DELETE CASCADE
) STRICT;

CREATE INDEX persona_lessons_review ON persona_lessons (site_id, status, updated_at DESC);
CREATE INDEX persona_lessons_use ON persona_lessons (site_id, persona_id, scope, room_id) WHERE status = 'approved';

-- 编辑过的原话不再是本条规则的有效来源。普通的历史删除不触发失效；
-- 清理后才收到编辑时走 INSERT，而原样重送不会影响审核状态。
CREATE TRIGGER persona_lessons_edited AFTER UPDATE OF teaching_source ON chat_messages
WHEN NEW.teaching_source <> OLD.teaching_source
BEGIN
  DELETE FROM persona_lessons WHERE site_id = NEW.site_id AND room_id = NEW.room_id AND message_id = NEW.id
    AND source_fingerprint <> NEW.teaching_source;
END;

CREATE TRIGGER persona_lessons_replaced AFTER INSERT ON chat_messages
BEGIN
  DELETE FROM persona_lessons WHERE site_id = NEW.site_id AND room_id = NEW.room_id AND message_id = NEW.id
    AND source_fingerprint <> NEW.teaching_source;
END;

CREATE TRIGGER persona_lessons_private_room AFTER UPDATE OF direct, comments ON chat_rooms
WHEN (NEW.direct OR NEW.comments) AND NOT (OLD.direct OR OLD.comments)
BEGIN
  DELETE FROM persona_lessons WHERE site_id = NEW.site_id AND room_id = NEW.id;
END;

-- 内置人设不在 personas 表里，只有自定义人设需要在这里清理。
CREATE TRIGGER persona_lessons_deleted_persona AFTER DELETE ON personas
BEGIN
  DELETE FROM persona_lessons WHERE persona_id = OLD.id;
END;
