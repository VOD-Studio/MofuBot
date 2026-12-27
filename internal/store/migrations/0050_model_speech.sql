-- 语音模型的演绎能力设置（情绪指令、声音事件标签、表现力档位与支持语言），放在后台配置中，不在代码里按模型名称判断。
ALTER TABLE models ADD COLUMN speech TEXT NOT NULL DEFAULT '{}';
