package local

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/gateway"
)

// Core 是在單一程序內執行的遊戲：角色 API、閘道與戰鬥房間共用一份本機存檔。
type Core struct {
	gateway    *gateway.Gateway
	handler    http.Handler
	store      *Store
	characters *account.Characters
}

// ErrInRun 表示爬塔期間不能匯入存檔。
var ErrInRun = errors.New("爬塔期間不能匯入存檔，回城後再試")

// Export 回傳整份存檔，供玩家備份。
func (c *Core) Export() []byte { return c.store.Export() }

// Import 以玩家備份的 data 取代存檔；失敗時存檔不變。成功後頁面需重新載入。
func (c *Core) Import(ctx context.Context, data []byte) error {
	if c.gateway.InRun(AccountID) {
		return ErrInRun
	}
	return c.store.Import(ctx, data, c.characters.Validate)
}

// New 以 store 的存檔組裝遊戲核心。
func New(ctx context.Context, c *content.Content, store *Store) (*Core, error) {
	salt, err := account.LoadForgeSalt(ctx, store)
	if err != nil {
		return nil, fmt.Errorf("準備命名鑄劍: %w", err)
	}
	// 沒有密碼可以保護，用最低的雜湊成本，避免拖慢啟動。
	accounts := account.NewService(store, account.Options{Hash: account.HashParams{Memory: 8, Time: 1, Threads: 1}})
	characters := account.NewCharacters(store, c).WithForgeSalt(salt)
	leaderboard := account.NewLeaderboard(store)
	g := gateway.New(c, accounts, characters, gateway.Options{Runs: leaderboard})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/battle/options", g.ServeCatalog)
	mux.Handle("/api/", account.NewHandler(accounts, account.HandlerOptions{
		Characters: characters, Leaderboard: leaderboard, Busy: g.InRun,
	}))
	return &Core{gateway: g, handler: mux, store: store, characters: characters}, nil
}

// Do 執行一個 HTTP API 請求，回傳狀態碼與內文。body 為空代表沒有內文。
func (c *Core) Do(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	r, err := http.NewRequestWithContext(ctx, method, path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("建立請求: %w", err)
	}
	if len(body) > 0 {
		r.Header.Set("Content-Type", "application/json")
	}
	// API 以 cookie 辨識登入；本機存檔的任何 token 都有效，見 Store.SessionAccount。
	r.AddCookie(&http.Cookie{Name: account.CookieName, Value: player.Username})
	w := &response{header: http.Header{}, status: http.StatusOK}
	c.handler.ServeHTTP(w, r)
	return w.status, w.body.Bytes(), nil
}

// Connect 服務本機玩家的即時連線到它中斷為止；新的連線會取代舊的。
func (c *Core) Connect(ctx context.Context, conn gateway.Conn) {
	c.gateway.Serve(ctx, conn, account.Identity{Account: player, SessionID: player.Username})
}

// Close 中止進行中的爬塔並結算，中斷所有連線。
func (c *Core) Close() { c.gateway.Close() }

// response 把 HTTP 回應收集在記憶體。
type response struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *response) Header() http.Header { return w.header }

func (w *response) WriteHeader(status int) { w.status = status }

func (w *response) Write(data []byte) (int, error) { return w.body.Write(data) }
