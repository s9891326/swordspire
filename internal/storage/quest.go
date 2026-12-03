package storage

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/s9891326/swordspire/internal/account"
)

// writeQuests 保存任務進度的累計次數與已領獎的任務；兩者只增不減。
func writeQuests(ctx context.Context, tx pgx.Tx, characterID int64, c account.Character) error {
	for key, count := range c.Counters {
		if _, err := tx.Exec(ctx,
			`INSERT INTO character_counters (character_id, key, count) VALUES ($1, $2, $3)
			 ON CONFLICT (character_id, key) DO UPDATE SET count = excluded.count`,
			characterID, key, count); err != nil {
			return err
		}
	}
	for quest := range c.Quests {
		if _, err := tx.Exec(ctx,
			`INSERT INTO character_quests (character_id, quest_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			characterID, quest); err != nil {
			return err
		}
	}
	return nil
}

// readQuests 讀取已領獎的任務；沒有時是 nil。
func readQuests(ctx context.Context, tx pgx.Tx, characterID int64) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `SELECT quest_id FROM character_quests WHERE character_id = $1`, characterID)
	if err != nil {
		return nil, err
	}
	var out map[string]bool
	var id string
	if _, err := pgx.ForEachRow(rows, []any{&id}, func() error {
		if out == nil {
			out = map[string]bool{}
		}
		out[id] = true
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}
