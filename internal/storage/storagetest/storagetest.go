// Package storagetest 為需要真實 PostgreSQL 的測試準備隔離的資料庫環境。
package storagetest

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// EnvURL 指定測試用資料庫（postgres:// 格式的連線字串）。
const EnvURL = "SWORDSPIRE_TEST_DATABASE_URL"

// URL 建立一個空的 schema 並回傳指向它的連線字串，測試結束後刪除。
// 沒有設定 EnvURL 時略過測試；CI 上則視為失敗，避免資料庫測試悄悄沒跑。
func URL(t *testing.T) string {
	t.Helper()
	base := os.Getenv(EnvURL)
	if base == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("CI 必須設定 %s", EnvURL)
		}
		t.Skipf("未設定 %s", EnvURL)
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("%s 格式錯誤", EnvURL)
	}

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("連線測試資料庫: %v", err)
	}
	schema := "test_" + strings.ToLower(rand.Text())
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("建立 schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("刪除 schema: %v", err)
		}
		_ = conn.Close(ctx)
	})

	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}
