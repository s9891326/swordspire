// Package server 提供 HTTP 路由與伺服器生命週期管理。
package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"
)

const readHeaderTimeout = 5 * time.Second

// NewHandler 建立 HTTP 路由；ws 處理 WebSocket 連線，battleOptions 回傳開戰選項，
// accounts 處理其餘的 /api 路徑，web 非 nil 時處理其他路徑。
func NewHandler(ws, battleOptions, accounts, web http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.Handle("GET /ws", ws)
	mux.Handle("GET /api/battle/options", battleOptions)
	mux.Handle("/api/", accounts)
	if web != nil {
		mux.Handle("/", web)
	}
	return mux
}

// NewStatic 提供 fsys 裡建置好的前端檔案，不列出目錄。fsys 沒有 index.html 時回傳錯誤。
func NewStatic(fsys fs.FS) (http.Handler, error) {
	if _, err := fs.Stat(fsys, "index.html"); err != nil {
		return nil, fmt.Errorf("前端目錄缺少 index.html: %w", err)
	}
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "不支援的方法", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path != "/" && strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	}), nil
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
