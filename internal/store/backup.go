package store

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	backupDirName        = "backups"
	backupPrefix         = "pre-s"
	maxPreMigrateBackups = 5
)

// Backup 是一次数据库迁移前自动保存的快照。
type Backup struct {
	Name          string    `json:"name"`
	SchemaVersion int       `json:"schema_version"`
	Bytes         int64     `json:"bytes"`
	CreatedAt     time.Time `json:"created_at"`
}

// SchemaVersion 返回当前程序包含的数据库迁移总数。
func SchemaVersion() int {
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return 0
	}
	return len(files)
}

// Backups 返回数据目录中自动保存的迁移前快照，最新的在前。
func Backups(dataDir string) ([]Backup, error) {
	dir := filepath.Join(dataDir, backupDirName)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Backup
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		schema, ok := parseBackupSchema(entry.Name())
		if !ok {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, Backup{
			Name:          entry.Name(),
			SchemaVersion: schema,
			Bytes:         info.Size(),
			CreatedAt:     info.ModTime().UTC(),
		})
	}
	slices.SortFunc(out, func(a, b Backup) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.Name, a.Name)
	})
	return out, nil
}

func parseBackupSchema(name string) (int, bool) {
	if !strings.HasPrefix(name, backupPrefix) || !strings.HasSuffix(name, ".db") {
		return 0, false
	}
	rest := strings.TrimPrefix(name, backupPrefix)
	num, _, ok := strings.Cut(rest, "-")
	if !ok || num == "" {
		return 0, false
	}
	n, err := strconv.Atoi(num)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// backupBeforeMigrate 在升级既有数据库前用 VACUUM INTO 留一份一致的快照，最多保留最近几份。
func backupBeforeMigrate(ctx context.Context, db *sql.DB, dbPath string, current int) (string, error) {
	if dbPath == "" || dbPath == ":memory:" || strings.HasPrefix(dbPath, "file:") {
		return "", nil
	}
	dir := filepath.Join(filepath.Dir(dbPath), backupDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	final := filepath.Join(dir, fmt.Sprintf("%s%04d-%s.db", backupPrefix, current, stamp))
	for i := 1; ; i++ {
		if _, err := os.Stat(final); errors.Is(err, os.ErrNotExist) {
			break
		}
		final = filepath.Join(dir, fmt.Sprintf("%s%04d-%s-%d.db", backupPrefix, current, stamp, i))
	}
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	tmp := final + ".tmp-" + hex.EncodeToString(suffix)
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, tmp); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	slog.Info("迁移前已保存数据库快照", "path", final, "schema", current)
	if err := pruneBackups(dir, maxPreMigrateBackups); err != nil {
		slog.Warn("清理旧的迁移前快照失败", "dir", dir, "error", err)
	}
	return final, nil
}

func pruneBackups(dir string, keep int) error {
	list, err := Backups(filepath.Dir(dir))
	if err != nil || len(list) <= keep {
		return err
	}
	var firstErr error
	for _, old := range list[keep:] {
		if err := os.Remove(filepath.Join(dir, old.Name)); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
