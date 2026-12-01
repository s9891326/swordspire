package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/s9891326/swordspire/internal/account"
)

// 角色資料表的唯一限制名稱。
const (
	characterAccountKey = "characters_account_id_key"
	characterNameKey    = "characters_name_key"
)

// CreateCharacter 新增剛建立的角色（沒有熟練度與素材）。
// 帳號已有角色時回傳 account.ErrCharacterExists，名稱已存在時回傳 account.ErrNameTaken。
func (s *Store) CreateCharacter(ctx context.Context, accountID int64, c account.Character) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO characters (account_id, name, weapon_id, level) VALUES ($1, $2, $3, $4)`,
		accountID, c.Name, c.WeaponID, c.Level)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		switch pgErr.ConstraintName {
		case characterAccountKey:
			return account.ErrCharacterExists
		case characterNameKey:
			// 帳號已有角色且名稱重複時，哪個限制先被檢查不固定。
			if _, err := s.Character(ctx, accountID); err == nil {
				return account.ErrCharacterExists
			}
			return account.ErrNameTaken
		}
	}
	if err != nil {
		return fmt.Errorf("新增角色: %w", err)
	}
	return nil
}

// Character 取得帳號的角色；沒有時回傳 account.ErrNoCharacter。
func (s *Store) Character(ctx context.Context, accountID int64) (account.Character, error) {
	var c account.Character
	// 以同一個唯讀 transaction 讀三張表，避免讀到結算到一半的狀態。
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		var err error
		_, c, err = readCharacter(ctx, tx, accountID, "")
		return err
	})
	if err != nil {
		return account.Character{}, fmt.Errorf("查詢角色: %w", err)
	}
	return c, nil
}

// UpdateCharacter 在單一 transaction 中鎖定角色、套用 change 並保存。
// 名稱與武器不會被修改，素材只增不減。
func (s *Store) UpdateCharacter(ctx context.Context, accountID int64, change func(*account.Character) error) (account.Character, error) {
	var c account.Character
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, read, err := readCharacter(ctx, tx, accountID, "FOR UPDATE")
		if err != nil {
			return err
		}
		c = read
		if err := change(&c); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE characters SET level = $2, exp = $3, unspent_points = $4,
			 strength_points = $5, agility_points = $6, coins = $7 WHERE id = $1`,
			id, c.Level, c.Exp, c.UnspentPoints, c.StrengthPoints, c.AgilityPoints, c.Coins); err != nil {
			return err
		}
		for weapon, points := range c.Proficiency {
			if _, err := tx.Exec(ctx,
				`INSERT INTO character_proficiency (character_id, weapon_id, points) VALUES ($1, $2, $3)
				 ON CONFLICT (character_id, weapon_id) DO UPDATE SET points = excluded.points`,
				id, weapon, points); err != nil {
				return err
			}
		}
		for item, quantity := range c.Items {
			if _, err := tx.Exec(ctx,
				`INSERT INTO character_items (character_id, item_id, quantity) VALUES ($1, $2, $3)
				 ON CONFLICT (character_id, item_id) DO UPDATE SET quantity = excluded.quantity`,
				id, item, quantity); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return account.Character{}, fmt.Errorf("更新角色: %w", err)
	}
	return c, nil
}

// readCharacter 讀取帳號的角色與它的資料表編號；lock 是附在角色查詢後的鎖定子句。
func readCharacter(ctx context.Context, tx pgx.Tx, accountID int64, lock string) (int64, account.Character, error) {
	var id int64
	var c account.Character
	err := tx.QueryRow(ctx,
		`SELECT id, name, weapon_id, level, exp, unspent_points, strength_points, agility_points, coins
		 FROM characters WHERE account_id = $1 `+lock, accountID).
		Scan(&id, &c.Name, &c.WeaponID, &c.Level, &c.Exp, &c.UnspentPoints, &c.StrengthPoints, &c.AgilityPoints, &c.Coins)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, account.Character{}, account.ErrNoCharacter
	}
	if err != nil {
		return 0, account.Character{}, err
	}
	if c.Proficiency, err = readCounts(ctx, tx,
		`SELECT weapon_id, points FROM character_proficiency WHERE character_id = $1`, id); err != nil {
		return 0, account.Character{}, err
	}
	if c.Items, err = readCounts(ctx, tx,
		`SELECT item_id, quantity FROM character_items WHERE character_id = $1`, id); err != nil {
		return 0, account.Character{}, err
	}
	return id, c, nil
}

// readCounts 讀取「ID、數量」兩欄的查詢結果。
func readCounts(ctx context.Context, tx pgx.Tx, query string, characterID int64) (map[string]int, error) {
	rows, err := tx.Query(ctx, query, characterID)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	var id string
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&id, &n}, func() error {
		out[id] = n
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}
