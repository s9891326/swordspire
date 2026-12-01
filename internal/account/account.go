// Package account 處理帳號註冊、登入與 session。
package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// SessionTTL 是 session 從登入起算的有效期限。
	SessionTTL = 7 * 24 * time.Hour

	minPassword = 8
	maxPassword = 128
	// maxHashing 限制同時計算雜湊的數量，避免大量請求耗盡記憶體。
	maxHashing = 4
)

var (
	// ErrUsernameTaken 表示帳號名稱已被使用。
	ErrUsernameTaken = errors.New("這個帳號名稱已被使用")
	// ErrBadCredentials 表示帳號不存在或密碼錯誤，兩者不可區分。
	ErrBadCredentials = errors.New("帳號或密碼錯誤")
	// ErrUnauthorized 表示 session 不存在、已過期或已登出。
	ErrUnauthorized = errors.New("尚未登入或登入已過期")
	// ErrNotFound 由 Store 回傳，表示查無資料。
	ErrNotFound = errors.New("查無資料")
)

// InputError 是玩家輸入不合規定，訊息可直接顯示給玩家。
type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

var usernamePattern = regexp.MustCompile(`^[a-z0-9_]{3,20}$`)

// Account 是一個帳號。
type Account struct {
	ID       int64
	Username string // 一律小寫
}

// Identity 是通過驗證的登入身分。
type Identity struct {
	Account Account
	// SessionID 區分同一帳號的不同登入，是 token 的雜湊，不能用來登入。
	SessionID string
}

// Store 保存帳號與 session。
type Store interface {
	CreateAccount(ctx context.Context, username, passwordHash string) (Account, error)
	Credentials(ctx context.Context, username string) (Account, string, error)
	CreateSession(ctx context.Context, tokenHash []byte, accountID int64, now, expiresAt time.Time) error
	SessionAccount(ctx context.Context, tokenHash []byte, now time.Time) (Account, error)
	DeleteSession(ctx context.Context, tokenHash []byte) error
}

// Options 調整 Service 的行為，零值欄位使用預設值。
type Options struct {
	Hash HashParams
	Now  func() time.Time
}

// Service 是帳號操作，可由多個 goroutine 同時使用。
type Service struct {
	store   Store
	hash    HashParams
	now     func() time.Time
	hashing chan struct{}
	// decoy 在帳號不存在時拿來驗證，讓回應時間與密碼錯誤相同。
	decoy string
}

// NewService 建立 Service。
func NewService(store Store, opts Options) *Service {
	if opts.Hash == (HashParams{}) {
		opts.Hash = DefaultHashParams
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Service{
		store: store, hash: opts.Hash, now: opts.Now,
		hashing: make(chan struct{}, maxHashing),
		decoy:   hashPassword("decoy", opts.Hash),
	}
}

// Register 建立帳號。名稱不分大小寫。
func (s *Service) Register(ctx context.Context, username, password string) (Account, error) {
	username = strings.ToLower(username)
	if !usernamePattern.MatchString(username) {
		return Account{}, &InputError{Message: "帳號需為 3～20 個英文字母、數字或底線"}
	}
	if !validPassword(password) {
		return Account{}, &InputError{Message: fmt.Sprintf("密碼長度需為 %d～%d 個字元", minPassword, maxPassword)}
	}
	release, err := s.acquire(ctx)
	if err != nil {
		return Account{}, err
	}
	hash := hashPassword(password, s.hash)
	release()
	a, err := s.store.CreateAccount(ctx, username, hash)
	if err != nil {
		return Account{}, fmt.Errorf("註冊: %w", err)
	}
	return a, nil
}

// Login 驗證帳號密碼，成功時回傳新的 session token。
func (s *Service) Login(ctx context.Context, username, password string) (string, Account, error) {
	username = strings.ToLower(username)
	// 不可能註冊成功的輸入不必查詢與雜湊，也不會透露帳號是否存在。
	if !usernamePattern.MatchString(username) || !validPassword(password) {
		return "", Account{}, ErrBadCredentials
	}
	a, hash, err := s.store.Credentials(ctx, username)
	found := err == nil
	if errors.Is(err, ErrNotFound) {
		hash = s.decoy
	} else if err != nil {
		return "", Account{}, fmt.Errorf("登入: %w", err)
	}
	release, err := s.acquire(ctx)
	if err != nil {
		return "", Account{}, err
	}
	ok, err := verifyPassword(password, hash)
	release()
	if err != nil {
		return "", Account{}, fmt.Errorf("驗證帳號 %d 的密碼: %w", a.ID, err)
	}
	if !found || !ok {
		return "", Account{}, ErrBadCredentials
	}

	raw := make([]byte, 32)
	// Go 1.24 起 rand.Read 不會回傳錯誤。
	_, _ = rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	if err := s.store.CreateSession(ctx, tokenHash(token), a.ID, now, now.Add(SessionTTL)); err != nil {
		return "", Account{}, fmt.Errorf("登入: %w", err)
	}
	return token, a, nil
}

// Authenticate 回傳 token 的登入身分；無效時回傳 ErrUnauthorized。
func (s *Service) Authenticate(ctx context.Context, token string) (Identity, error) {
	if token == "" {
		return Identity{}, ErrUnauthorized
	}
	hash := tokenHash(token)
	a, err := s.store.SessionAccount(ctx, hash, s.now())
	if errors.Is(err, ErrNotFound) {
		return Identity{}, ErrUnauthorized
	}
	if err != nil {
		return Identity{}, fmt.Errorf("驗證 session: %w", err)
	}
	return Identity{Account: a, SessionID: sessionID(hash)}, nil
}

// Logout 讓 token 失效，回傳它的 SessionID。token 本來就無效不算錯誤。
func (s *Service) Logout(ctx context.Context, token string) (string, error) {
	hash := tokenHash(token)
	if err := s.store.DeleteSession(ctx, hash); err != nil {
		return "", fmt.Errorf("登出: %w", err)
	}
	return sessionID(hash), nil
}

// acquire 等待一個雜湊名額。
func (s *Service) acquire(ctx context.Context) (release func(), err error) {
	select {
	case s.hashing <- struct{}{}:
		return func() { <-s.hashing }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("等待密碼雜湊: %w", ctx.Err())
	}
}

func validPassword(password string) bool {
	n := utf8.RuneCountInString(password)
	return n >= minPassword && n <= maxPassword
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func sessionID(hash []byte) string {
	return base64.RawURLEncoding.EncodeToString(hash)
}
