// Package server 提供 HTTP 路由與伺服器生命週期管理。
package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

const readHeaderTimeout = 5 * time.Second

// NewHandler 建立 HTTP 路由；ws 處理 WebSocket 連線，battleOptions 回傳開戰選項，
// accounts 處理其餘的 /api 路徑。
func NewHandler(ws, battleOptions, accounts http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.Handle("GET /ws", ws)
	mux.Handle("GET /api/battle/options", battleOptions)
	mux.Handle("/api/", accounts)
	return mux
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	// 寫入失敗代表客戶端已斷線，無需處理。
	_, _ = io.WriteString(w, `{"status":"ok"}`)
}

// Run 在 ln 上提供服務，直到 ctx 取消後安全關閉。
// 進行中的請求超過 shutdownTimeout 仍未完成時，強制中斷並回傳錯誤。
func Run(ctx context.Context, ln net.Listener, h http.Handler, shutdownTimeout time.Duration) error {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: readHeaderTimeout}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", errors.Join(err, srv.Close()))
	}
	return nil
}
