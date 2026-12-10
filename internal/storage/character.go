package storage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/s9891326/swordspire/internal/account"
)

// 角色資料表的唯一限制名稱。
const (
	characterAccountKey = "characters_account_id_key"
	characterNameKey    = "characters_name_key"
)

// CreateCharacter 新增剛建立的角色與它的起始道具、裝備（沒有熟練度）。
// 帳號已有角色時回傳 account.ErrCharacterExists，名稱已存在時回傳 account.ErrNameTaken。
func (s *Store) CreateCharacter(ctx context.Context, accountID int64, c account.Character) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO characters (account_id, name, weapon_id, level) VALUES ($1, $2, $3, $4) RETURNING id`,
			accountID, c.Name, c.WeaponID, c.Level).Scan(&id); err != nil {
			return err
		}
		if err := writeItems(ctx, tx, id, c.Items); err != nil {
			return err
		}
		// 複製後寫入，不改呼叫端的資料。
		return writeEquipment(ctx, tx, id, slices.Clone(c.Equipment))
	})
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
	// 以同一個唯讀 transaction 讀各張表，避免讀到結算到一半的狀態。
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
// 名稱不會被修改；數量歸零的道具移除，不在 c.Equipment 裡的裝備刪除（賣出）。
func (s *Store) UpdateCharacter(ctx context.Context, accountID int64, change func(*account.Character) error) (account.Character, error) {
	return s.update(ctx, accountID, "", change)
}

// UpdateCharacterOnce 同 UpdateCharacter，但同一個角色的同一個 requestID 只會執行一次：
// 已執行過就不呼叫 change，直接回傳目前的狀態。change 失敗時連同請求編號一起回復，可以重試。
func (s *Store) UpdateCharacterOnce(ctx context.Context, accountID int64, requestID string, change func(*account.Character) error) (account.Character, error) {
	return s.update(ctx, accountID, requestID, change)
}

func (s *Store) update(ctx context.Context, accountID int64, requestID string, change func(*account.Character) error) (account.Character, error) {
	var c account.Character
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, read, err := readCharacter(ctx, tx, accountID, "FOR UPDATE")
		if err != nil {
			return err
		}
		c = read
		if requestID != "" {
			if _, err := tx.Exec(ctx,
				`DELETE FROM shop_receipts WHERE character_id = $1 AND created_at < now() - interval '1 day'`,
				id); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx,
				`INSERT INTO shop_receipts (character_id, request_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
				id, requestID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return nil // 已執行過
			}
		}
		if err := change(&c); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE characters SET level = $2, exp = $3, unspent_points = $4,
			 strength_points = $5, agility_points = $6, coins = $7, weapon_id = $8,
			 vitality_points = $18, spirit_points = $19, luck_points = $20, locked_items = $21, title = $22,
			 unlocked_stages = $9, forging = $10, record_clears = $11, record_wipes = $12, record_floor = $13,
			 record_damage = $14, record_taken = $15, record_parries = $16, record_switches = $17 WHERE id = $1`,
			id, c.Level, c.Exp, c.UnspentPoints, c.StrengthPoints, c.AgilityPoints, c.Coins, c.WeaponID, unlockedStages(c), c.Forging,
			c.Record.Clears, c.Record.Wipes, c.Record.HighestFloor, c.Record.Damage, c.Record.Taken, c.Record.Parries, c.Record.Switches,
			c.VitalityPoints, c.SpiritPoints, c.LuckPoints, lockedItems(c), c.Title); err != nil {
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
		for weapon, skills := range c.Loadouts {
			if _, err := tx.Exec(ctx,
				`INSERT INTO character_loadouts (character_id, weapon_id, skill_ids) VALUES ($1, $2, $3)
				 ON CONFLICT (character_id, weapon_id) DO UPDATE SET skill_ids = excluded.skill_ids`,
				id, weapon, append([]string{}, skills...)); err != nil { // 空清單存成空陣列而不是 NULL
				return err
			}
		}
		if err := writeQuests(ctx, tx, id, c); err != nil {
			return err
		}
		if err := writeItems(ctx, tx, id, c.Items); err != nil {
			return err
		}
		return writeEquipment(ctx, tx, id, c.Equipment)
	})
	if err != nil {
		return account.Character{}, fmt.Errorf("更新角色: %w", err)
	}
	return c, nil
}

// writeItems 保存道具數量，移除歸零的道具。
func writeItems(ctx context.Context, tx pgx.Tx, characterID int64, items map[string]int) error {
	for item, quantity := range items {
		query := `INSERT INTO character_items (character_id, item_id, quantity) VALUES ($1, $2, $3)
			 ON CONFLICT (character_id, item_id) DO UPDATE SET quantity = excluded.quantity`
		args := []any{characterID, item, quantity}
		if quantity == 0 {
			query, args = `DELETE FROM character_items WHERE character_id = $1 AND item_id = $2`, args[:2]
		}
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			return err
		}
	}
	for item, quantity := range items {
		if quantity == 0 {
			delete(items, item)
		}
	}
	return nil
}

// writeEquipment 保存裝備，刪除不在 equipment 裡的裝備，並把新裝備的編號填回 equipment。
func writeEquipment(ctx context.Context, tx pgx.Tx, characterID int64, equipment []account.Equipment) error {
	// 不在清單裡的裝備是賣出的，刪除。
	kept := make([]int64, 0, len(equipment))
	for _, e := range equipment {
		if e.ID != 0 {
			kept = append(kept, e.ID)
		}
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM character_equipment WHERE character_id = $1 AND NOT (id = ANY($2))`, characterID, kept); err != nil {
		return err
	}
	// 先清空所有欄位，交換裝備時才不會暫時違反唯一限制。
	if _, err := tx.Exec(ctx, `UPDATE character_equipment SET slot = NULL WHERE character_id = $1`, characterID); err != nil {
		return err
	}
	for i := range equipment {
		e := &equipment[i]
		quality := e.Quality
		if quality == 0 {
			quality = 100 // 沒有設定品質的裝備視為標準品質
			e.Quality = quality
		}
		args := []any{characterID, e.ItemID, string(e.Slot), e.Attack, e.Defense, e.Strength, e.Agility,
			quality, e.Enhance, strings.Join(e.EnhanceSteps, ","),
			e.Name, e.AttackPct, e.StrengthPct, e.AgilityPct, e.ForgeRequest, e.Durability, e.MaxDurability, e.Locked, e.Maker}
		if e.ID == 0 {
			if err := tx.QueryRow(ctx,
				`INSERT INTO character_equipment
				 (character_id, item_id, slot, attack, defense, strength, agility, quality, enhance, enhance_path,
				  custom_name, attack_pct, strength_pct, agility_pct, forge_request, durability, max_durability, locked, maker)
				 VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19) RETURNING id`,
				args...).Scan(&e.ID); err != nil {
				return err
			}
			continue
		}
		tag, err := tx.Exec(ctx,
			`UPDATE character_equipment SET item_id = $2, slot = NULLIF($3, ''), attack = $4, defense = $5,
			 strength = $6, agility = $7, quality = $8, enhance = $9, enhance_path = $10,
			 custom_name = $11, attack_pct = $12, strength_pct = $13, agility_pct = $14, forge_request = $15,
			 durability = $16, max_durability = $17, locked = $18, maker = $19
			 WHERE character_id = $1 AND id = $20`,
			append(args, e.ID)...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("裝備 %d 不屬於這個角色", e.ID)
		}
	}
	return nil
}

// readEquipment 依取得順序讀取角色的裝備。
func readEquipment(ctx context.Context, tx pgx.Tx, characterID int64) ([]account.Equipment, error) {
	rows, err := tx.Query(ctx,
		`SELECT id, item_id, COALESCE(slot, ''), attack, defense, strength, agility, quality, enhance, enhance_path,
		        custom_name, attack_pct, strength_pct, agility_pct, forge_request, durability, max_durability, locked, maker
		 FROM character_equipment WHERE character_id = $1 ORDER BY id`, characterID)
	if err != nil {
		return nil, err
	}
	var out []account.Equipment
	var e account.Equipment
	var slot, path string
	if _, err := pgx.ForEachRow(rows, []any{&e.ID, &e.ItemID, &slot, &e.Attack, &e.Defense, &e.Strength, &e.Agility, &e.Quality,
		&e.Enhance, &path, &e.Name, &e.AttackPct, &e.StrengthPct, &e.AgilityPct, &e.ForgeRequest, &e.Durability, &e.MaxDurability, &e.Locked, &e.Maker}, func() error {
		e.Slot = account.Slot(slot)
		e.EnhanceSteps = nil
		if path != "" {
			e.EnhanceSteps = strings.Split(path, ",")
		}
		out = append(out, e)
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// readCharacter 讀取帳號的角色與它的資料表編號；lock 是附在角色查詢後的鎖定子句。
func readCharacter(ctx context.Context, tx pgx.Tx, accountID int64, lock string) (int64, account.Character, error) {
	var id int64
	var c account.Character
	err := tx.QueryRow(ctx,
		`SELECT id, name, weapon_id, level, exp, unspent_points, strength_points, agility_points, vitality_points, spirit_points, luck_points, coins, unlocked_stages, forging,
		 record_clears, record_wipes, record_floor, record_damage, record_taken, record_parries, record_switches, locked_items, title
		 FROM characters WHERE account_id = $1 `+lock, accountID).
		Scan(&id, &c.Name, &c.WeaponID, &c.Level, &c.Exp, &c.UnspentPoints, &c.StrengthPoints, &c.AgilityPoints, &c.VitalityPoints, &c.SpiritPoints, &c.LuckPoints, &c.Coins, &c.UnlockedStages, &c.Forging,
			&c.Record.Clears, &c.Record.Wipes, &c.Record.HighestFloor, &c.Record.Damage, &c.Record.Taken, &c.Record.Parries, &c.Record.Switches, &c.LockedItems, &c.Title)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, account.Character{}, account.ErrNoCharacter
	}
	if err != nil {
		return 0, account.Character{}, err
	}
	if len(c.LockedItems) == 0 {
		c.LockedItems = nil // 沒有鎖定時是 nil
	}
	if c.Proficiency, err = readCounts(ctx, tx,
		`SELECT weapon_id, points FROM character_proficiency WHERE character_id = $1`, id); err != nil {
		return 0, account.Character{}, err
	}
	if c.Loadouts, err = readLoadouts(ctx, tx, id); err != nil {
		return 0, account.Character{}, err
	}
	if c.Items, err = readCounts(ctx, tx,
		`SELECT item_id, quantity FROM character_items WHERE character_id = $1`, id); err != nil {
		return 0, account.Character{}, err
	}
	if c.Counters, err = readCounts(ctx, tx,
		`SELECT key, count FROM character_counters WHERE character_id = $1`, id); err != nil {
		return 0, account.Character{}, err
	}
	if len(c.Counters) == 0 {
		c.Counters = nil // 沒有紀錄時是 nil
	}
	if c.Quests, err = readQuests(ctx, tx, id); err != nil {
		return 0, account.Character{}, err
	}
	if c.Equipment, err = readEquipment(ctx, tx, id); err != nil {
		return 0, account.Character{}, err
	}
	return id, c, nil
}

// readLoadouts 讀取各武器配置的劍技。
func readLoadouts(ctx context.Context, tx pgx.Tx, characterID int64) (map[string][]string, error) {
	rows, err := tx.Query(ctx, `SELECT weapon_id, skill_ids FROM character_loadouts WHERE character_id = $1`, characterID)
	if err != nil {
		return nil, err
	}
	var out map[string][]string // 沒有配置時是 nil
	var weapon string
	var skills []string
	if _, err := pgx.ForEachRow(rows, []any{&weapon, &skills}, func() error {
		if out == nil {
			out = map[string][]string{}
		}
		out[weapon] = slices.Clone(skills)
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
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

// unlockedStages 是寫入 unlocked_stages 的值；欄位不接受 NULL，沒有解鎖時寫入預設的第 1 層第 1 關。
func unlockedStages(c account.Character) []int {
	if len(c.UnlockedStages) == 0 {
		return []int{1}
	}
	return c.UnlockedStages
}

// lockedItems 是要寫進資料庫的鎖定道具；沒有時是空陣列而不是 NULL。
func lockedItems(c account.Character) []string {
	if c.LockedItems == nil {
		return []string{}
	}
	return c.LockedItems
}
