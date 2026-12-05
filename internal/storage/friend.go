package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/s9891326/swordspire/internal/account"
)

// Friendships 列出所有與帳號角色有好友或邀請關係的角色；自己沒有角色時回傳 account.ErrNoCharacter。
func (s *Store) Friendships(ctx context.Context, accountID int64) ([]account.FriendEntry, error) {
	var out []account.FriendEntry
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		self, err := characterID(ctx, tx, accountID)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			`SELECT c.account_id, c.name, c.level, c.weapon_id, f.accepted, f.requester_id = $1
			 FROM friendships f
			 JOIN characters c ON c.id = CASE WHEN f.requester_id = $1 THEN f.addressee_id ELSE f.requester_id END
			 WHERE f.requester_id = $1 OR f.addressee_id = $1`, self)
		if err != nil {
			return err
		}
		var e account.FriendEntry
		var accepted, mine bool
		_, err = pgx.ForEachRow(rows, []any{&e.AccountID, &e.Name, &e.Level, &e.WeaponID, &accepted, &mine}, func() error {
			e.State = linkState(accepted, mine)
			out = append(out, e)
			return nil
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("查詢好友: %w", err)
	}
	return out, nil
}

// UpdateFriendship 在單一 transaction 中鎖定雙方角色，以 change 修改關係並保存，回傳對方的帳號。
func (s *Store) UpdateFriendship(ctx context.Context, accountID int64, name string, change func(*account.Link) error) (int64, error) {
	var otherAccount int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		self, err := characterID(ctx, tx, accountID)
		if err != nil {
			return err
		}
		var other int64
		err = tx.QueryRow(ctx,
			`SELECT id, account_id FROM characters WHERE lower(name) = lower($1)`, name).Scan(&other, &otherAccount)
		if errors.Is(err, pgx.ErrNoRows) {
			return account.ErrFriendNotFound
		}
		if err != nil {
			return err
		}
		if other == self {
			return account.ErrFriendSelf
		}
		// 依 ID 順序鎖定，雙方同時操作時不會死結，數量上限也不會超過。
		if _, err := tx.Exec(ctx,
			`SELECT 1 FROM characters WHERE id IN ($1, $2) ORDER BY id FOR NO KEY UPDATE`, self, other); err != nil {
			return err
		}
		link, err := readLink(ctx, tx, self, other)
		if err != nil {
			return err
		}
		before := link.State
		if err := change(&link); err != nil {
			return err
		}
		if link.State == before {
			return nil
		}
		return writeLink(ctx, tx, self, other, link.State)
	})
	if err != nil {
		return 0, fmt.Errorf("保存好友關係: %w", err)
	}
	return otherAccount, nil
}

// characterID 回傳帳號的角色 ID；沒有時回傳 account.ErrNoCharacter。
func characterID(ctx context.Context, tx pgx.Tx, accountID int64) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `SELECT id FROM characters WHERE account_id = $1`, accountID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, account.ErrNoCharacter
	}
	return id, err
}

func linkState(accepted, mine bool) account.LinkState {
	switch {
	case accepted:
		return account.LinkFriends
	case mine:
		return account.LinkOutgoing
	default:
		return account.LinkIncoming
	}
}

// readLink 讀取兩個角色目前的關係與數量；需已鎖定雙方。
func readLink(ctx context.Context, tx pgx.Tx, self, other int64) (account.Link, error) {
	var l account.Link
	var accepted, mine bool
	err := tx.QueryRow(ctx,
		`SELECT accepted, requester_id = $1 FROM friendships
		 WHERE (requester_id = $1 AND addressee_id = $2) OR (requester_id = $2 AND addressee_id = $1)`,
		self, other).Scan(&accepted, &mine)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		l.State = account.LinkNone
	case err != nil:
		return l, err
	default:
		l.State = linkState(accepted, mine)
	}
	err = tx.QueryRow(ctx,
		`SELECT
		   count(*) FILTER (WHERE accepted AND $1 IN (requester_id, addressee_id)),
		   count(*) FILTER (WHERE NOT accepted AND requester_id = $1),
		   count(*) FILTER (WHERE accepted AND $2 IN (requester_id, addressee_id)),
		   count(*) FILTER (WHERE NOT accepted AND addressee_id = $2)
		 FROM friendships
		 WHERE requester_id IN ($1, $2) OR addressee_id IN ($1, $2)`,
		self, other).Scan(&l.Friends, &l.Outgoing, &l.OtherFriends, &l.OtherIncoming)
	return l, err
}

// writeLink 把兩個角色的關係改成 state。
func writeLink(ctx context.Context, tx pgx.Tx, self, other int64, state account.LinkState) error {
	if _, err := tx.Exec(ctx,
		`DELETE FROM friendships
		 WHERE (requester_id = $1 AND addressee_id = $2) OR (requester_id = $2 AND addressee_id = $1)`,
		self, other); err != nil {
		return err
	}
	if state == account.LinkNone {
		return nil
	}
	requester, addressee := self, other
	if state == account.LinkIncoming {
		requester, addressee = other, self
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO friendships (requester_id, addressee_id, accepted) VALUES ($1, $2, $3)`,
		requester, addressee, state == account.LinkFriends)
	return err
}
