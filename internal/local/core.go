package local

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/gateway"
	"github.com/s9891326/swordspire/internal/peer"
)

// Core 是在單一程序內執行的遊戲：角色 API、閘道與戰鬥房間共用一份本機存檔。
type Core struct {
	node       *peer.Node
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
	if c.busy(AccountID) {
		return ErrInRun
	}
	return c.store.Import(ctx, data, c.characters.Validate)
}

// peerKeyName 是存檔中代表玩家身分的金鑰，好友與隊長以它辨識同一個人。
const peerKeyName = "peer_key"

// Options 是與其他玩家連線需要的設定，所有欄位必填。
type Options struct {
	Network peer.Network
	Friends peer.FriendNetwork
	Version string // 不同版本不能組隊
}

// New 以 store 的存檔組裝遊戲核心。
func New(ctx context.Context, c *content.Content, store *Store, opts Options) (*Core, error) {
	salt, err := account.LoadForgeSalt(ctx, store)
	if err != nil {
		return nil, fmt.Errorf("準備命名鑄劍: %w", err)
	}
	// 沒有密碼可以保護，用最低的雜湊成本，避免拖慢啟動。
	accounts := account.NewService(store, account.Options{Hash: account.HashParams{Memory: 8, Time: 1, Threads: 1}})
	characters := account.NewCharacters(store, c).WithForgeSalt(salt)
	leaderboard := account.NewLeaderboard(store)
	key, err := loadKey(ctx, store)
	if err != nil {
		return nil, err
	}
	node := peer.New(ctx, peer.Config{
		Network: opts.Network, Version: opts.Version, Key: key, Characters: characters, Runs: leaderboard,
		FriendNetwork: opts.Friends, FriendStore: store,
		Self: account.Identity{Account: player, SessionID: player.Username},
	})
	g := gateway.New(c, accounts, node.Characters(), gateway.Options{Runs: node.Runs(), FixedLeader: true})
	node.Attach(g)
	if err := node.LoadFriends(ctx); err != nil {
		return nil, err
	}

	core := &Core{node: node, gateway: g, store: store, characters: characters}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/battle/options", g.ServeCatalog)
	friendsAPI{node: node, content: c}.register(mux)
	mux.Handle("/api/", account.NewHandler(accounts, account.HandlerOptions{
		Characters: characters, Leaderboard: leaderboard, Busy: core.busy,
	}))
	core.handler = mux
	return core, nil
}

// busy 回報玩家是否正在爬塔，不論主機是自己還是隊長。
func (c *Core) busy(accountID int64) bool { return c.gateway.InRun(accountID) || c.node.Busy() }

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
	c.node.Connect(ctx, conn)
}

// Node 是與其他玩家連線的端點，頁面把連線事件交給它。
func (c *Core) Node() *peer.Node { return c.node }

// loadKey 讀取玩家的金鑰，第一次使用時產生。
func loadKey(ctx context.Context, store *Store) (ed25519.PrivateKey, error) {
	candidate := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(candidate); err != nil {
		return nil, fmt.Errorf("產生玩家金鑰: %w", err)
	}
	seed, err := store.Secret(ctx, peerKeyName, candidate)
	if err != nil {
		return nil, fmt.Errorf("讀取玩家金鑰: %w", err)
	}
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("%w: 玩家金鑰長度不正確", ErrBadSave)
	}
	return ed25519.NewKeyFromSeed(seed), nil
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
