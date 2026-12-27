-- 渠道里关掉的插件，没有记下的都能用。place 是网站或平台账号的编号
CREATE TABLE plugin_places_off (
    plugin TEXT NOT NULL REFERENCES plugins(id) ON DELETE CASCADE,
    place  TEXT NOT NULL,
    PRIMARY KEY (place, plugin)
) STRICT, WITHOUT ROWID;
CREATE TRIGGER site_plugins_deleted AFTER DELETE ON sites BEGIN
    DELETE FROM plugin_places_off WHERE place = old.id;
END;
CREATE TRIGGER platform_plugins_deleted AFTER DELETE ON platforms BEGIN
    DELETE FROM plugin_places_off WHERE place = old.id;
END;
