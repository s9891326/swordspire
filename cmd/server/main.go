// Command server 啟動劍塔紀元遊戲伺服器。
package main

import (
	"context"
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
	"github.com/s9891326/swordspire/internal/server"
	"github.com/s9891326/swordspire/internal/storage"
	"github.com/s9891326/swordspire/migrations"
)

const (
	shutdownTimeout = 10 * time.Second
	startupTimeout  = 30 * time.Second // 連線資料庫與 migration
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

	accounts := account.NewService(store, account.Options{})
	characters := account.NewCharacters(store, gameContent)
	handler, ws := newHandler(gameContent, accounts, characters, cfg.CookieSecure)
	// HTTP 關閉流程不處理 WebSocket 連線，由閘道自行中斷。
	defer ws.Close()

	if err := server.Run(ctx, ln, handler, shutdownTimeout); err != nil {
		return err
	}
	slog.Info("伺服器已關閉")
	return nil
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

// newHandler 組裝 HTTP 路由與 WebSocket 閘道。
func newHandler(c *content.Content, accounts *account.Service, characters *account.Characters, cookieSecure bool) (http.Handler, *gateway.Gateway) {
	ws := gateway.New(c, accounts, characters, gateway.Options{})
	api := account.NewHandler(accounts, account.HandlerOptions{
		SecureCookie: cookieSecure, OnLogout: ws.Disconnect, Characters: characters, Busy: ws.InRun,
	})
	return server.NewHandler(ws, http.HandlerFunc(ws.ServeCatalog), api), ws
}
