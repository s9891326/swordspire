package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/s9891326/swordspire/internal/account"
)

// SaveFirstClear 在單一 transaction 中保存首殺紀錄（WLD-08），回傳是否真的寫入：
// 這一關已有紀錄，或沒有任何隊員有角色時不寫入。
func (s *Store) SaveFirstClear(ctx context.Context, floor int, members []account.RunMember) (bool, error) {
	var first bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// 同時通過的兩隊中，後到的會等前一個 transaction 結束，再因主鍵衝突略過。
		tag, err := tx.Exec(ctx, `INSERT INTO floor_first_clears (floor) VALUES ($1) ON CONFLICT DO NOTHING`, floor)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		saved := int64(0)
		for seat, m := range members {
			tag, err := tx.Exec(ctx,
				`INSERT INTO floor_first_clear_members (floor, seat, character_id, name, weapon, weapon_kind)
				 SELECT $1, $2, id, $4, $5, $6 FROM characters WHERE account_id = $3`,
				floor, seat, m.AccountID, m.Name, m.Weapon, m.WeaponKind)
			if err != nil {
				return err
			}
			saved += tag.RowsAffected()
		}
		if saved == 0 {
			_, err = tx.Exec(ctx, `DELETE FROM floor_first_clears WHERE floor = $1`, floor)
			return err
		}
		first = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("保存首殺紀錄: %w", err)
	}
	return first, nil
}

// FirstClears 依關卡由高到低列出首殺紀錄；隊員的稱號是目前掛上的。
func (s *Store) FirstClears(ctx context.Context) ([]account.FirstClear, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT f.floor, f.cleared_at, c.account_id, m.name, m.weapon, m.weapon_kind, c.title
		 FROM floor_first_clears f
		 JOIN floor_first_clear_members m ON m.floor = f.floor
		 JOIN characters c ON c.id = m.character_id
		 ORDER BY f.floor DESC, m.seat`)
	if err != nil {
		return nil, fmt.Errorf("查詢首殺紀錄: %w", err)
	}
	var out []account.FirstClear
	var f account.FirstClear
	var m account.RunMember
	_, err = pgx.ForEachRow(rows, []any{&f.Floor, &f.ClearedAt, &m.AccountID, &m.Name, &m.Weapon, &m.WeaponKind, &m.Title}, func() error {
		if len(out) == 0 || out[len(out)-1].Floor != f.Floor {
			out = append(out, account.FirstClear{Floor: f.Floor, ClearedAt: f.ClearedAt})
		}
		last := &out[len(out)-1]
		last.Members = append(last.Members, m)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("查詢首殺紀錄: %w", err)
	}
	return out, nil
}
