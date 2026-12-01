// Package storage 以 PostgreSQL 存取遊戲資料。
package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/s9891326/swordspire/internal/account"
)

// uniqueViolation 是 PostgreSQL 違反唯一限制的錯誤碼。
const uniqueViolation = "23505"

// Store 是資料庫連線池，可由多個 goroutine 同時使用。
type Store struct {
	pool *pgxpool.Pool
}

// Open 連線到 url 指定的資料庫並確認可用。使用完畢呼叫 Close。
func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("設定資料庫連線: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("連線資料庫: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Close 關閉連線池。
func (s *Store) Close() {
	s.pool.Close()
}

// CreateAccount 新增帳號；名稱已存在時回傳 account.ErrUsernameTaken。
func (s *Store) CreateAccount(ctx context.Context, username, passwordHash string) (account.Account, error) {
	a := account.Account{Username: username}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO accounts (username, password_hash) VALUES ($1, $2) RETURNING id`,
		username, passwordHash).Scan(&a.ID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return account.Account{}, account.ErrUsernameTaken
	}
	if err != nil {
		return account.Account{}, fmt.Errorf("新增帳號: %w", err)
	}
	return a, nil
}

// Credentials 依名稱取得帳號與密碼雜湊；沒有時回傳 account.ErrNotFound。
func (s *Store) Credentials(ctx context.Context, username string) (account.Account, string, error) {
	a := account.Account{Username: username}
	var hash string
	err := s.pool.QueryRow(ctx,
		`SELECT id, password_hash FROM accounts WHERE username = $1`, username).Scan(&a.ID, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Account{}, "", account.ErrNotFound
	}
	if err != nil {
		return account.Account{}, "", fmt.Errorf("查詢帳號: %w", err)
	}
	return a, hash, nil
}

// CreateSession 新增 session，並清掉這個帳號在 now 已過期的 session。
func (s *Store) CreateSession(ctx context.Context, tokenHash []byte, accountID int64, now, expiresAt time.Time) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`DELETE FROM sessions WHERE account_id = $1 AND expires_at <= $2`, accountID, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO sessions (token_hash, account_id, expires_at) VALUES ($1, $2, $3)`,
			tokenHash, accountID, expiresAt)
		return err
	})
	if err != nil {
		return fmt.Errorf("新增 session: %w", err)
	}
	return nil
}

// SessionAccount 取得在 now 仍有效的 session 所屬帳號；沒有時回傳 account.ErrNotFound。
func (s *Store) SessionAccount(ctx context.Context, tokenHash []byte, now time.Time) (account.Account, error) {
	var a account.Account
	err := s.pool.QueryRow(ctx,
		`SELECT a.id, a.username FROM sessions s JOIN accounts a ON a.id = s.account_id
		 WHERE s.token_hash = $1 AND s.expires_at > $2`, tokenHash, now).Scan(&a.ID, &a.Username)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Account{}, account.ErrNotFound
	}
	if err != nil {
		return account.Account{}, fmt.Errorf("查詢 session: %w", err)
	}
	return a, nil
}

// DeleteSession 刪除 session；不存在不算錯誤。
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("刪除 session: %w", err)
	}
	return nil
}
