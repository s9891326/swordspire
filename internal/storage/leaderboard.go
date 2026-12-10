package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/s9891326/swordspire/internal/account"
)

// SaveRun 在單一 transaction 中保存一趟爬塔紀錄（WLD-16）；沒有角色的隊員略過，一個隊員都沒有時不保存。
func (s *Store) SaveRun(ctx context.Context, run account.TowerRun) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx,
			`INSERT INTO tower_runs (start_floor, best_floor, end_floor, wiped) VALUES ($1, $2, $3, $4) RETURNING id`,
			run.StartFloor, run.BestFloor, run.EndFloor, run.Wiped).Scan(&id)
		if err != nil {
			return err
		}
		saved := int64(0)
		for seat, m := range run.Members {
			tag, err := tx.Exec(ctx,
				`INSERT INTO tower_run_members (run_id, seat, character_id, name, weapon, weapon_kind)
				 SELECT $1, $2, id, $4, $5, $6 FROM characters WHERE account_id = $3`,
				id, seat, m.AccountID, m.Name, m.Weapon, m.WeaponKind)
			if err != nil {
				return err
			}
			saved += tag.RowsAffected()
		}
		if saved == 0 {
			_, err = tx.Exec(ctx, `DELETE FROM tower_runs WHERE id = $1`, id)
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("保存爬塔紀錄: %w", err)
	}
	return nil
}

// Leaderboard 回傳每個角色的最佳一趟，依最高關由高到低、結束時間由早到晚排序，最多 limit 列。
func (s *Store) Leaderboard(ctx context.Context, limit int) ([]account.RankEntry, error) {
	var out []account.RankEntry
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT c.account_id, c.name, c.level, c.title, b.id, b.start_floor, b.best_floor, b.end_floor, b.wiped, b.ended_at
			 FROM (
			     SELECT DISTINCT ON (m.character_id) m.character_id, r.*
			     FROM tower_run_members m JOIN tower_runs r ON r.id = m.run_id
			     ORDER BY m.character_id, r.best_floor DESC, r.ended_at, r.id
			 ) AS b
			 JOIN characters c ON c.id = b.character_id
			 ORDER BY b.best_floor DESC, b.ended_at, b.id, c.id
			 LIMIT $1`, limit)
		if err != nil {
			return err
		}
		var e account.RankEntry
		var runID int64
		var ids []int64
		_, err = pgx.ForEachRow(rows, []any{&e.AccountID, &e.Name, &e.Level, &e.Title, &runID,
			&e.Run.StartFloor, &e.Run.BestFloor, &e.Run.EndFloor, &e.Run.Wiped, &e.EndedAt}, func() error {
			e.Run.Members = []account.RunMember{}
			out = append(out, e)
			ids = append(ids, runID)
			return nil
		})
		if err != nil || len(ids) == 0 {
			return err
		}
		members := map[int64][]account.RunMember{}
		rows, err = tx.Query(ctx,
			`SELECT m.run_id, c.account_id, m.name, m.weapon, m.weapon_kind, c.title
			 FROM tower_run_members m JOIN characters c ON c.id = m.character_id
			 WHERE m.run_id = ANY($1) ORDER BY m.run_id, m.seat`, ids)
		if err != nil {
			return err
		}
		var m account.RunMember
		_, err = pgx.ForEachRow(rows, []any{&runID, &m.AccountID, &m.Name, &m.Weapon, &m.WeaponKind, &m.Title}, func() error {
			members[runID] = append(members[runID], m)
			return nil
		})
		if err != nil {
			return err
		}
		for i, id := range ids {
			if list := members[id]; list != nil {
				out[i].Run.Members = list
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("查詢排行榜: %w", err)
	}
	return out, nil
}
