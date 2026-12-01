package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// migrationLock 是 advisory lock 的鍵，避免多個伺服器同時 migration。
const migrationLock int64 = 0x5357_4f52_4453 // "SWORDS"

var migrationName = regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.sql$`)

type migration struct {
	version  int
	name     string
	sql      string
	checksum string
}

// loadMigrations 讀取並驗證 migration 檔，依版本排序。
func loadMigrations(files fs.FS) ([]migration, error) {
	// Glob 的結果依檔名排序，檔名的版本固定四位數，所以等同依版本排序。
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, fmt.Errorf("列出 migration: %w", err)
	}
	list := make([]migration, 0, len(names))
	for i, name := range names {
		match := migrationName.FindStringSubmatch(name)
		if match == nil {
			return nil, fmt.Errorf("migration 檔名 %q 不符合 0001_說明.sql", name)
		}
		version, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, fmt.Errorf("migration %s 版本: %w", name, err)
		}
		if version != i+1 {
			return nil, fmt.Errorf("migration %s: 版本必須從 0001 起連續遞增，這裡應為 %04d", name, i+1)
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, fmt.Errorf("讀取 migration %s: %w", name, err)
		}
		// 換行字元不同（Windows checkout）不算修改。
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		sum := sha256.Sum256([]byte(text))
		list = append(list, migration{version: version, name: name, sql: text, checksum: hex.EncodeToString(sum[:])})
	}
	return list, nil
}

// pending 比對已套用的紀錄（依版本排序的 checksum），回傳尚未套用的 migration。
func pending(list []migration, applied []string) ([]migration, error) {
	if len(applied) > len(list) {
		return nil, fmt.Errorf("資料庫版本 %04d 比程式支援的 %04d 新", len(applied), len(list))
	}
	for i, checksum := range applied {
		if list[i].checksum != checksum {
			return nil, fmt.Errorf("migration %s 套用後被修改過", list[i].name)
		}
	}
	return list[len(applied):], nil
}

// Migrate 把資料庫升級到 files 的最新版本。
// 所有待套用的版本在同一個 transaction 內完成，任何一個失敗就全部不套用。
func (s *Store) Migrate(ctx context.Context, files fs.FS) error {
	list, err := loadMigrations(files)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// 鎖在 transaction 結束時自動釋放。
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLock); err != nil {
			return fmt.Errorf("取得 migration 鎖: %w", err)
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
			version    integer     PRIMARY KEY,
			name       text        NOT NULL,
			checksum   text        NOT NULL,
			applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
			return fmt.Errorf("建立 schema_migrations: %w", err)
		}
		rows, err := tx.Query(ctx, `SELECT checksum FROM schema_migrations ORDER BY version`)
		if err != nil {
			return fmt.Errorf("讀取已套用版本: %w", err)
		}
		applied, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return fmt.Errorf("讀取已套用版本: %w", err)
		}
		todo, err := pending(list, applied)
		if err != nil {
			return err
		}
		for _, m := range todo {
			// 不帶參數的 Exec 使用 simple protocol，一個檔案可含多個陳述式。
			if _, err := tx.Exec(ctx, m.sql); err != nil {
				return fmt.Errorf("套用 %s: %w", m.name, err)
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO schema_migrations (version, name, checksum) VALUES ($1, $2, $3)`,
				m.version, m.name, m.checksum); err != nil {
				return fmt.Errorf("記錄 %s: %w", m.name, err)
			}
			slog.Info("套用 migration", "name", m.name)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("migration: %w", err)
	}
	return nil
}
