-- 人格只绑定相处约定，不绑定网站、群或用户的客观事实。旧记忆没有可靠的人格依据，不倒推。
ALTER TABLE chat_messages ADD COLUMN addressed_persona TEXT NOT NULL DEFAULT '';
ALTER TABLE room_memories ADD COLUMN persona_id TEXT NOT NULL DEFAULT '';
ALTER TABLE memories ADD COLUMN persona_id TEXT NOT NULL DEFAULT '';

CREATE TRIGGER rapport_deleted_persona AFTER DELETE ON personas
BEGIN
  DELETE FROM room_memories WHERE persona_id = OLD.id;
  DELETE FROM memories WHERE persona_id = OLD.id;
END;
