package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenSkipsPreMigrateBackupForFreshAndUpToDateDB(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mofubot.db")

	db, err := Open(t.Context(), path)
	if err != nil {
		t.Fatalf("首次打开失败: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("关闭失败: %v", err)
	}
	list, err := Backups(dir)
	if err != nil {
		t.Fatalf("读取快照列表失败: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("新建数据库不应生成迁移前快照，得到 %d 份", len(list))
	}

	// 已是最新版本再次打开也不应生成快照。
	db, err = Open(t.Context(), path)
	if err != nil {
		t.Fatalf("再次打开失败: %v", err)
	}
	_ = db.Close()
	list, err = Backups(dir)
	if err != nil {
		t.Fatalf("读取快照列表失败: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("已是最新版本的数据库不应生成快照，得到 %d 份", len(list))
	}
}

func TestOpenCreatesSnapshotBeforeMigratingOlderDB(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mofubot.db")

	// 手工构造一个停在 0001_sites.sql 的旧数据库。
	raw, err := migrations.ReadFile("migrations/0001_sites.sql")
	if err != nil {
		t.Fatalf("读取 0001 迁移失败: %v", err)
	}
	seed, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("打开种子库失败: %v", err)
	}
	if _, err := seed.ExecContext(t.Context(), string(raw)+"\nPRAGMA user_version = 1;"); err != nil {
		_ = seed.Close()
		t.Fatalf("初始化种子库失败: %v", err)
	}
	if _, err := seed.ExecContext(t.Context(), `INSERT INTO sites (id, name, key_hash, created_at) VALUES ('s1', 'demo', X'68617368', 1767225600)`); err != nil {
		_ = seed.Close()
		t.Fatalf("写入种子数据失败: %v", err)
	}
	if err := seed.Close(); err != nil {
		t.Fatalf("关闭种子库失败: %v", err)
	}

	db, err := Open(t.Context(), path)
	if err != nil {
		t.Fatalf("升级打开失败: %v", err)
	}
	defer func() { _ = db.Close() }()

	// 线上数据库已升级到最新版本。
	var liveVersion int
	if err := db.Read.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&liveVersion); err != nil {
		t.Fatalf("读取线上版本失败: %v", err)
	}
	if liveVersion != SchemaVersion() {
		t.Fatalf("线上 schema=%d，期望 %d", liveVersion, SchemaVersion())
	}

	// 自动快照已生成，且保留了迁移前的 user_version=1 与数据。
	list, err := Backups(dir)
	if err != nil {
		t.Fatalf("读取快照列表失败: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("期望 1 份迁移前快照，得到 %d 份", len(list))
	}
	if list[0].SchemaVersion != 1 || list[0].Bytes <= 0 {
		t.Fatalf("快照信息异常: %+v", list[0])
	}
	snapPath := filepath.Join(dir, backupDirName, list[0].Name)
	snap, err := sql.Open("sqlite", "file:"+snapPath+"?mode=ro")
	if err != nil {
		t.Fatalf("打开快照失败: %v", err)
	}
	defer func() { _ = snap.Close() }()
	var snapVersion int
	if err := snap.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&snapVersion); err != nil {
		t.Fatalf("读取快照版本失败: %v", err)
	}
	if snapVersion != 1 {
		t.Fatalf("快照 schema=%d，期望 1", snapVersion)
	}
	var name string
	if err := snap.QueryRowContext(t.Context(), "SELECT name FROM sites WHERE id = 's1'").Scan(&name); err != nil || name != "demo" {
		t.Fatalf("快照数据不完整: name=%q err=%v", name, err)
	}
}

func TestPruneBackupsKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	bdir := filepath.Join(dir, backupDirName)
	if err := os.MkdirAll(bdir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= 7; i++ {
		p := filepath.Join(bdir, fmt.Sprintf("pre-s%04d-20261220-00000%d.db", i, i))
		if err := os.WriteFile(p, []byte("ok"), 0o600); err != nil {
			t.Fatal(err)
		}
		ts := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(p, ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	// 无关文件不被删除。
	other := filepath.Join(bdir, "manual-keep.db")
	if err := os.WriteFile(other, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := pruneBackups(bdir, maxPreMigrateBackups); err != nil {
		t.Fatalf("清理快照失败: %v", err)
	}
	list, err := Backups(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != maxPreMigrateBackups {
		t.Fatalf("期望保留 %d 份，得到 %d 份", maxPreMigrateBackups, len(list))
	}
	if list[0].SchemaVersion != 7 || list[len(list)-1].SchemaVersion != 3 {
		t.Fatalf("保留顺序不对: newest=%d oldest=%d", list[0].SchemaVersion, list[len(list)-1].SchemaVersion)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("无关文件被误删: %v", err)
	}
}

func TestBackupBeforeMigrateSkipsMemoryDB(t *testing.T) {
	got, err := backupBeforeMigrate(context.Background(), nil, ":memory:", 1)
	if err != nil || got != "" {
		t.Fatalf("内存库不应生成快照: got=%q err=%v", got, err)
	}
}
