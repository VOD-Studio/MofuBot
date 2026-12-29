-- 普通的账号设置保存不能解除紧急暂停。重启、换令牌和切换人设也都保留。
ALTER TABLE platforms ADD COLUMN paused INTEGER NOT NULL DEFAULT 0;

-- 每个账号每类问题只保留最新一次和累计数，不存请求、聊天内容或完整响应。
CREATE TABLE telegram_alerts (
  platform_id TEXT NOT NULL REFERENCES platforms(id) ON DELETE CASCADE,
  kind        TEXT NOT NULL,
  method      TEXT NOT NULL,
  status      INTEGER NOT NULL,
  detail      TEXT NOT NULL,
  occurred_at INTEGER NOT NULL,
  hits        INTEGER NOT NULL,
  seen        INTEGER NOT NULL,
  PRIMARY KEY (platform_id, kind)
) STRICT;
