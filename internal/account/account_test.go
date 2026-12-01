package account

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// cheap 讓測試不必付出正式的雜湊成本。
var cheap = HashParams{Memory: 64, Time: 1, Threads: 1}

type stored struct {
	account Account
	hash    string
}

type session struct {
	accountID int64
	expiresAt time.Time
}

type memStore struct {
	mu       sync.Mutex
	accounts map[string]stored
	sessions map[string]session
	err      error // 非 nil 時所有操作失敗
}

func newMemStore() *memStore {
	return &memStore{accounts: map[string]stored{}, sessions: map[string]session{}}
}

func (m *memStore) CreateAccount(_ context.Context, username, hash string) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return Account{}, m.err
	}
	if _, ok := m.accounts[username]; ok {
		return Account{}, ErrUsernameTaken
	}
	a := Account{ID: int64(len(m.accounts) + 1), Username: username}
	m.accounts[username] = stored{a, hash}
	return a, nil
}

func (m *memStore) Credentials(_ context.Context, username string) (Account, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return Account{}, "", m.err
	}
	s, ok := m.accounts[username]
	if !ok {
		return Account{}, "", ErrNotFound
	}
	return s.account, s.hash, nil
}

func (m *memStore) CreateSession(_ context.Context, hash []byte, id int64, _, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.sessions[string(hash)] = session{id, expiresAt}
	return nil
}

func (m *memStore) SessionAccount(_ context.Context, hash []byte, now time.Time) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return Account{}, m.err
	}
	s, ok := m.sessions[string(hash)]
	if ok && s.expiresAt.After(now) {
		for _, a := range m.accounts {
			if a.account.ID == s.accountID {
				return a.account, nil
			}
		}
	}
	return Account{}, ErrNotFound
}

func (m *memStore) DeleteSession(_ context.Context, hash []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	delete(m.sessions, string(hash))
	return nil
}

func TestRegisterValidation(t *testing.T) {
	long := strings.Repeat("密", maxPassword)
	tests := []struct {
		name, username, password string
		ok                       bool
	}{
		{"最短", "abc", "12345678", true},
		{"最長", strings.Repeat("a", 20), long, true},
		{"名稱太短", "ab", "12345678", false},
		{"名稱太長", strings.Repeat("a", 21), "12345678", false},
		{"名稱非法字元", "a b!", "12345678", false},
		{"名稱非英數", "劍士一號", "12345678", false},
		{"密碼太短", "carol", "1234567", false},
		{"密碼太長", "carol", long + "密", false},
	}
	s := NewService(newMemStore(), Options{Hash: cheap})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Register(context.Background(), tt.username, tt.password)
			if tt.ok {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			var input *InputError
			if !errors.As(err, &input) || input.Message == "" {
				t.Fatalf("err = %v，應為 InputError", err)
			}
		})
	}
}

func TestSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := NewService(store, Options{Hash: cheap, Now: func() time.Time { return now }})

	if _, err := s.Register(ctx, "Alice", "password-1"); err != nil {
		t.Fatal(err)
	}
	if hash := store.accounts["alice"].hash; !strings.HasPrefix(hash, "$argon2id$") || strings.Contains(hash, "password-1") {
		t.Fatalf("儲存的密碼 = %q", hash)
	}
	if _, err := s.Register(ctx, "ALICE", "password-2"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("重複名稱 err = %v", err)
	}

	for _, bad := range [][2]string{{"alice", "wrong-password"}, {"nobody", "password-1"}, {"a!", "password-1"}, {"alice", "x"}} {
		if _, _, err := s.Login(ctx, bad[0], bad[1]); !errors.Is(err, ErrBadCredentials) {
			t.Errorf("Login%v err = %v", bad, err)
		}
	}

	token, a, err := s.Login(ctx, "aLiCe", "password-1")
	if err != nil || a.Username != "alice" || token == "" {
		t.Fatalf("Login = %q %+v %v", token, a, err)
	}
	if _, ok := store.sessions[token]; ok {
		t.Error("不應儲存 token 原值")
	}
	second, _, err := s.Login(ctx, "alice", "password-1")
	if err != nil || second == token {
		t.Fatalf("第二次登入 token 應不同: %v", err)
	}

	identity, err := s.Authenticate(ctx, token)
	if err != nil || identity.Account != a || identity.SessionID == "" || identity.SessionID == token {
		t.Fatalf("Authenticate = %+v %v", identity, err)
	}
	id, err := s.Logout(ctx, token)
	if err != nil || id != identity.SessionID {
		t.Fatalf("Logout = %q %v", id, err)
	}
	for _, invalid := range []string{token, "", "garbage"} {
		if _, err := s.Authenticate(ctx, invalid); !errors.Is(err, ErrUnauthorized) {
			t.Errorf("Authenticate(%q) err = %v", invalid, err)
		}
	}

	now = now.Add(SessionTTL - time.Second)
	if _, err := s.Authenticate(ctx, second); err != nil {
		t.Errorf("期限內 err = %v", err)
	}
	now = now.Add(time.Second)
	if _, err := s.Authenticate(ctx, second); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("到期 err = %v", err)
	}
}

func TestStoreFailure(t *testing.T) {
	ctx := context.Background()
	broken := errors.New("資料庫離線")
	store := newMemStore()
	store.err = broken
	s := NewService(store, Options{Hash: cheap})

	_, registerErr := s.Register(ctx, "alice", "password-1")
	_, _, loginErr := s.Login(ctx, "alice", "password-1")
	_, authErr := s.Authenticate(ctx, "token")
	_, logoutErr := s.Logout(ctx, "token")
	for i, err := range []error{registerErr, loginErr, authErr, logoutErr} {
		if !errors.Is(err, broken) {
			t.Errorf("操作 %d err = %v", i, err)
		}
	}
}

func TestVerifyPassword(t *testing.T) {
	good := hashPassword("secret-password", cheap)
	if ok, err := verifyPassword("secret-password", good); !ok || err != nil {
		t.Fatalf("正確密碼 = %v %v", ok, err)
	}
	if ok, err := verifyPassword("other-password", good); ok || err != nil {
		t.Fatalf("錯誤密碼 = %v %v", ok, err)
	}
	if hashPassword("secret-password", cheap) == good {
		t.Error("鹽值應不同")
	}
	for _, bad := range []string{
		"", "plain", strings.Replace(good, "argon2id", "argon2i", 1),
		strings.Replace(good, "v=19", "v=1", 1),
		strings.Replace(good, "t=1", "t=0", 1),
		strings.Replace(good, "p=1", "p=0", 1),
		good[:len(good)-4],
	} {
		if _, err := verifyPassword("secret-password", bad); err == nil {
			t.Errorf("verifyPassword(%q) 應回傳錯誤", bad)
		}
	}
}

func TestHandler(t *testing.T) {
	var loggedOut []string
	h := NewHandler(NewService(newMemStore(), Options{Hash: cheap}), HandlerOptions{
		SecureCookie: true, OnLogout: func(id string) { loggedOut = append(loggedOut, id) },
	})
	const jsonType = "application/json"
	const alice = `{"username":"alice","password":"password-1"}`
	var cookie *http.Cookie
	// check 送出請求並確認狀態碼與內文。
	check := func(method, path, contentType, body string, status int, contains string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || !strings.Contains(w.Body.String(), contains) {
			t.Fatalf("%s %s %q: %d %s，want %d %s", method, path, body, w.Code, w.Body, status, contains)
		}
		return w
	}

	check("GET", "/api/session", "", "", 401, "unauthorized")
	check("POST", "/api/register", "text/plain", alice, 415, "invalid_input")
	for _, body := range []string{
		"", "junk", `{"username":"alice","password":"password-1","admin":true}`, alice + alice,
		`{"username":"` + strings.Repeat("a", maxBody) + `"}`,
	} {
		check("POST", "/api/register", jsonType, body, 400, "invalid_input")
	}
	check("POST", "/api/register", jsonType, `{"username":"alice","password":"1"}`, 400, "密碼長度")
	check("POST", "/api/register", jsonType+"; charset=utf-8", alice, 201, `"alice"`)
	check("POST", "/api/register", jsonType, alice, 409, "username_taken")
	check("POST", "/api/login", jsonType, `{"username":"alice","password":"password-2"}`, 401, "bad_credentials")

	login := check("POST", "/api/login", jsonType, alice, 200, `"alice"`)
	cookies := login.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %v", cookies)
	}
	cookie = cookies[0]
	if cookie.Name != CookieName || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.MaxAge <= 0 {
		t.Errorf("cookie = %+v", cookie)
	}
	if strings.Contains(login.Body.String(), cookie.Value) {
		t.Error("回應內文不應含 token")
	}
	check("GET", "/api/session", "", "", 200, `"alice"`)

	logout := check("POST", "/api/logout", "", "", 204, "")
	if c := logout.Result().Cookies(); len(c) != 1 || c[0].MaxAge >= 0 || len(loggedOut) != 1 {
		t.Errorf("登出後 cookie = %v，OnLogout = %v", c, loggedOut)
	}
	check("GET", "/api/session", "", "", 401, "unauthorized")
}

func TestHandlerInternalError(t *testing.T) {
	store := newMemStore()
	store.err = errors.New("secret detail")
	h := NewHandler(NewService(store, Options{Hash: cheap}), HandlerOptions{})
	r := httptest.NewRequest("GET", "/api/session", nil)
	r.AddCookie(&http.Cookie{Name: CookieName, Value: "token"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 || strings.Contains(w.Body.String(), "secret detail") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}
