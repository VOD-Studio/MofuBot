-- 用过插件的人和聊天室，插件只能通知他们。owner 与插件存储里的归属相同
CREATE TABLE plugin_contacts (
    plugin          TEXT NOT NULL REFERENCES plugins(id) ON DELETE CASCADE,
    site_id         TEXT NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    owner           TEXT NOT NULL,
    -- 本人用过插件的私聊，为空时写进窗口的对话 conversation_id
    room            TEXT NOT NULL DEFAULT '',
    conversation_id TEXT NOT NULL DEFAULT '',
    -- 本人不想收到
    muted           INTEGER NOT NULL DEFAULT 0,
    -- 最近一次通知是哪天，那天通知了几条
    day             TEXT NOT NULL DEFAULT '',
    sent            INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (plugin, site_id, owner)
) STRICT, WITHOUT ROWID;
-- 定时任务上次执行的时间，重启后据此补上错过的
CREATE TABLE plugin_runs (
    plugin TEXT NOT NULL REFERENCES plugins(id) ON DELETE CASCADE,
    task   TEXT NOT NULL,
    ran_at INTEGER NOT NULL,
    PRIMARY KEY (plugin, task)
) STRICT, WITHOUT ROWID;
