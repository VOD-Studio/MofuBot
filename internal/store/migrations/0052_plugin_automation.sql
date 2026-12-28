-- 插件持久化定时任务：作用域由宿主绑定并记录，停用后不触发，卸载时清理。
CREATE TABLE plugin_schedules (
	plugin_id    TEXT    NOT NULL,
	id           TEXT    NOT NULL,
	scope_kind   TEXT    NOT NULL,
	site_id      TEXT    NOT NULL DEFAULT '',
	room_id      TEXT    NOT NULL DEFAULT '',
	user_id      TEXT    NOT NULL DEFAULT '',
	owner        TEXT    NOT NULL DEFAULT '',
	persona_id   TEXT    NOT NULL DEFAULT '',
	kind         TEXT    NOT NULL,
	expr         TEXT    NOT NULL,
	timezone     TEXT    NOT NULL DEFAULT 'UTC',
	misfire      TEXT    NOT NULL DEFAULT 'skip',
	payload      TEXT    NOT NULL DEFAULT '{}',
	next_run_at  INTEGER NOT NULL,
	last_run_at  INTEGER NOT NULL DEFAULT 0,
	last_error   TEXT    NOT NULL DEFAULT '',
	created_at   INTEGER NOT NULL,
	PRIMARY KEY (plugin_id, id)
);

CREATE INDEX idx_plugin_schedules_due ON plugin_schedules (next_run_at);

-- 插件主动通知主题订阅：在交互调用里由宿主绑定目标，支持公开源拉取后的主题扇出。
CREATE TABLE plugin_notify_subscriptions (
	plugin_id    TEXT    NOT NULL,
	topic        TEXT    NOT NULL,
	target_key   TEXT    NOT NULL,
	category     TEXT    NOT NULL DEFAULT '',
	site_id      TEXT    NOT NULL,
	room_id      TEXT    NOT NULL DEFAULT '',
	owner        TEXT    NOT NULL DEFAULT '',
	persona_id   TEXT    NOT NULL DEFAULT '',
	created_at   INTEGER NOT NULL,
	PRIMARY KEY (plugin_id, topic, target_key)
);

CREATE INDEX idx_plugin_notify_subs_topic ON plugin_notify_subscriptions (plugin_id, topic);

-- 主动通知退订记录：category 为空表示退订该插件全部主动通知。
CREATE TABLE plugin_notify_optouts (
	plugin_id    TEXT    NOT NULL,
	target_key   TEXT    NOT NULL,
	category     TEXT    NOT NULL DEFAULT '',
	created_at   INTEGER NOT NULL,
	PRIMARY KEY (plugin_id, target_key, category)
);

-- 主动通知投递账本：用部分唯一索引保证同一幂等键对同一目标最多成功投递一次，同时记录抑制与失败原因供诊断。
CREATE TABLE plugin_notify_ledger (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	plugin_id       TEXT    NOT NULL,
	idempotency_key TEXT    NOT NULL,
	target_key      TEXT    NOT NULL,
	site_id         TEXT    NOT NULL DEFAULT '',
	room_id         TEXT    NOT NULL DEFAULT '',
	category        TEXT    NOT NULL DEFAULT '',
	status          TEXT    NOT NULL,
	reason          TEXT    NOT NULL DEFAULT '',
	created_at      INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_plugin_notify_sent
	ON plugin_notify_ledger (plugin_id, idempotency_key, target_key)
	WHERE status = 'sent';

CREATE INDEX idx_plugin_notify_ledger_plugin_time ON plugin_notify_ledger (plugin_id, created_at);
CREATE INDEX idx_plugin_notify_ledger_target_time ON plugin_notify_ledger (target_key, created_at);
