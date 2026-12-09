// Command server 啟動劍塔紀元遊戲伺服器。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/config"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/gateway"
	"github.com/s9891326/swordspire/internal/metrics"
	"github.com/s9891326/swordspire/internal/server"
	"github.com/s9891326/swordspire/internal/storage"
	"github.com/s9891326/swordspire/migrations"
)

const (
	shutdownTimeout      = 10 * time.Second
	startupTimeout       = 30 * time.Second // 連線資料庫與 migration
	metricsHeaderTimeout = 5 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// 收到第一個訊號後恢復預設行為，再按一次即可強制結束。
	context.AfterFunc(ctx, stop)

	if err := run(ctx); err != nil {
		slog.Error("伺服器異常結束", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("讀取設定: %w", err)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})))

	// 內容有誤時在接受連線前就啟動失敗。
	gameContent, err := content.Load(os.DirFS(cfg.ContentDir))
	if err != nil {
		return fmt.Errorf("載入遊戲內容 %s:\n%w", cfg.ContentDir, err)
	}
	slog.Info("遊戲內容載入完成",
		"skills", len(gameContent.Skills), "weapons", len(gameContent.Weapons),
		"items", len(gameContent.Items), "monsters", len(gameContent.Monsters),
		"styles", len(gameContent.Styles))

	store, err := openStore(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer store.Close()

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("監聽 %s: %w", cfg.Addr, err)
	}
	slog.Info("伺服器啟動", "addr", ln.Addr().String())

	var web http.Handler
	if cfg.WebDir != "" {
		if web, err = server.NewStatic(os.DirFS(cfg.WebDir)); err != nil {
			return fmt.Errorf("%s=%q: %w", config.EnvWebDir, cfg.WebDir, err)
		}
	}
	stats := &metrics.Metrics{}
	if cfg.MetricsAddr != "" {
		stop, err := serveMetrics(cfg.MetricsAddr, stats)
		if err != nil {
			return err
		}
		// 最後才關閉：中止爬塔期間仍可讀取指標。
		defer stop()
	}

	accounts := account.NewService(store, account.Options{})
	salt, err := account.LoadForgeSalt(ctx, store)
	if err != nil {
		return err
	}
	characters := account.NewCharacters(store, gameContent).WithForgeSalt(salt)
	handler, ws := newHandler(gameContent, accounts, characters, handlerOptions{
		friends: account.NewFriends(store), leaderboard: account.NewLeaderboard(store),
		cookieSecure: cfg.CookieSecure, web: web, metrics: stats,
	})
	// HTTP 關閉流程不處理 WebSocket 連線；閘道自行中止爬塔、結算後中斷連線。
	// 資料庫在這之後才關閉。
	defer ws.Close()

	if err := server.Run(ctx, ln, handler, shutdownTimeout); err != nil {
		return err
	}
	slog.Info("伺服器已關閉")
	return nil
}

// serveMetrics 在另一個位址提供 GET /metrics，回傳關閉函式。
func serveMetrics(addr string, h http.Handler) (func(), error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("監聽指標位址 %s: %w", addr, err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", h)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: metricsHeaderTimeout}
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			slog.Error("指標端點異常結束", "error", err)
		}
	}()
	slog.Info("指標端點啟動", "addr", ln.Addr().String())
	return func() { _ = srv.Close() }, nil
}

// openStore 連線資料庫並升級到最新版本，在接受連線前完成。
func openStore(ctx context.Context, url string) (*storage.Store, error) {
	ctx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()
	store, err := storage.Open(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := store.Migrate(ctx, migrations.Files); err != nil {
		store.Close()
		return nil, err
	}
	return store, nil
}

// handlerOptions 是組裝路由時的設定，零值是不提供網頁、不收集指標。
type handlerOptions struct {
	friends      *account.Friends     // nil 時不提供好友功能
	leaderboard  *account.Leaderboard // nil 時不保存爬塔紀錄、不提供排行榜
	cookieSecure bool
	web          http.Handler
	metrics      gateway.Recorder
}

// newHandler 組裝 HTTP 路由與 WebSocket 閘道。
func newHandler(c *content.Content, accounts *account.Service, characters *account.Characters, opts handlerOptions) (http.Handler, *gateway.Gateway) {
	gatewayOpts := gateway.Options{Metrics: opts.metrics}
	if opts.leaderboard != nil {
		gatewayOpts.Runs = opts.leaderboard
	}
	if opts.friends != nil {
		gatewayOpts.Friends = opts.friends
	}
	ws := gateway.New(c, accounts, characters, gatewayOpts)
	api := account.NewHandler(accounts, account.HandlerOptions{
		SecureCookie: opts.cookieSecure, OnLogout: ws.Disconnect, Characters: characters, Busy: ws.InRun,
		Friends: opts.friends, Presence: ws.Presence, OnFriendChange: ws.FriendsChanged, Leaderboard: opts.leaderboard,
	})
	return server.NewHandler(ws, http.HandlerFunc(ws.ServeCatalog), api, opts.web), ws
}
