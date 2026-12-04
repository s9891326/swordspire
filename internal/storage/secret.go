package storage

import (
	"context"
	"fmt"
)

// Secret 回傳名為 name 的機密值；還沒有時先把 candidate 存進去再回傳。
// 同時啟動的多個程序會拿到同一個值。
func (s *Store) Secret(ctx context.Context, name string, candidate []byte) ([]byte, error) {
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO server_secrets (name, value) VALUES ($1, $2) ON CONFLICT (name) DO NOTHING`,
		name, candidate); err != nil {
		return nil, fmt.Errorf("保存機密值 %s: %w", name, err)
	}
	var value []byte
	if err := s.pool.QueryRow(ctx, `SELECT value FROM server_secrets WHERE name = $1`, name).Scan(&value); err != nil {
		return nil, fmt.Errorf("讀取機密值 %s: %w", name, err)
	}
	return value, nil
}
