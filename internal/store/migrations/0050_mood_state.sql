-- 角色动态心情，保存连续情绪维度与有效期。私聊与聊天窗口各自独立，定时清理过期记录。
CREATE TABLE mood_states (
    key        TEXT PRIMARY KEY,
    persona_id TEXT NOT NULL,
    summary    TEXT NOT NULL DEFAULT '',
    valence    REAL NOT NULL DEFAULT 0,
    arousal    REAL NOT NULL DEFAULT 0,
    intensity  REAL NOT NULL DEFAULT 0,
    source     TEXT NOT NULL DEFAULT '',
    private    INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
) STRICT;
CREATE INDEX mood_states_expires ON mood_states (expires_at);
