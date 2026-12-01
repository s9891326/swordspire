package gateway

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/coder/websocket"

	"github.com/s9891326/swordspire/internal/account"
)

// fakeAuth 接受「帳號編號:登入名稱」格式的 token。
type fakeAuth struct {
	mu      sync.Mutex
	revoked map[string]bool
	err     error // 非 nil 時驗證一律失敗
}

func newFakeAuth() *fakeAuth { return &fakeAuth{revoked: make(map[string]bool)} }

func (a *fakeAuth) Authenticate(_ context.Context, token string) (account.Identity, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err != nil {
		return account.Identity{}, a.err
	}
	id, session, _ := strings.Cut(token, ":")
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || a.revoked[session] {
		return account.Identity{}, account.ErrUnauthorized
	}
	return account.Identity{Account: account.Account{ID: n}, SessionID: session}, nil
}

var accounts atomic.Int64

// newToken 是一個新帳號的 token，不同呼叫的連線互不影響。
func newToken() string {
	n := strconv.FormatInt(accounts.Add(1), 10)
	return n + ":s" + n
}

func withToken(token string) *websocket.DialOptions {
	return &websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {account.CookieName + "=" + token}}}
}

// dialStatus 嘗試連線，回傳被拒絕時的 HTTP 狀態碼。
func dialStatus(t *testing.T, url string, opts *websocket.DialOptions) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, url, opts)
	if err == nil {
		_ = conn.CloseNow()
		t.Fatal("連線應被拒絕")
	}
	if resp == nil {
		t.Fatalf("沒有回應: %v", err)
	}
	return resp.StatusCode
}

func TestUnauthorizedRejected(t *testing.T) {
	_, url := serve(t, slowTicks)
	tests := []struct {
		name string
		opts *websocket.DialOptions
	}{
		{"沒有 cookie", nil},
		{"無效 token", withToken("bad")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dialStatus(t, url, tt.opts); got != http.StatusUnauthorized {
				t.Errorf("status = %d，want 401", got)
			}
		})
	}
}

func TestAuthFailure(t *testing.T) {
	g, url := serve(t, slowTicks)
	auth := g.auth.(*fakeAuth)
	auth.mu.Lock()
	auth.err = errors.New("資料庫離線")
	auth.mu.Unlock()
	if got := dialStatus(t, url, withToken(newToken())); got != http.StatusInternalServerError {
		t.Errorf("status = %d，want 500", got)
	}
}

// established 送一則訊息並等回應，確認伺服器已完成連線登記。
func (c *client) established() {
	c.t.Helper()
	c.send(`{"type":"nope","seq":1}`)
	c.wantError(1, codeUnknownType)
}

func TestNewConnectionReplacesOld(t *testing.T) {
	_, url := serve(t, slowTicks)
	other := dial(t, url)
	other.established()

	first := dialAs(t, url, "900:a")
	first.established()
	second := dialAs(t, url, "900:b")
	first.wantClose(StatusReplaced)
	second.established()
	// 舊連線結束後，帳號仍以新連線登記，第三條連線要能踢掉它。
	third := dialAs(t, url, "900:b")
	second.wantClose(StatusReplaced)
	third.established()
	other.established()
}

func TestDisconnect(t *testing.T) {
	g, url := serve(t, slowTicks)
	target := dialAs(t, url, "901:out")
	target.established()
	other := dial(t, url)
	other.established()

	g.Disconnect("unknown")
	target.established()
	g.Disconnect("out")
	target.wantClose(StatusLoggedOut)
	other.established()
}
