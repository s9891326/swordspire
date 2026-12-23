//go:build !js

package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/coder/websocket"

	"github.com/s9891326/swordspire/internal/account"
)

// ServeHTTP 接受已登入的 WebSocket 連線並服務到它中斷為止。跨來源的瀏覽器連線會被拒絕。
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !g.begin() {
		http.Error(w, "伺服器關閉中", http.StatusServiceUnavailable)
		return
	}
	defer g.conns.Done()

	token := account.Token(r)
	identity, err := g.auth.Authenticate(r.Context(), token)
	if errors.Is(err, account.ErrUnauthorized) {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	if err != nil {
		slog.Error("驗證 WebSocket 連線失敗", "error", err)
		http.Error(w, "伺服器發生錯誤", http.StatusInternalServerError)
		return
	}

	ws, err := websocket.Accept(w, r, nil)
	if err != nil { // Accept 已寫出錯誤回應
		slog.Debug("拒絕 WebSocket 連線", "error", err)
		return
	}
	ws.SetReadLimit(g.opts.ReadLimit)
	g.serve(r.Context(), socket{ws}, identity, func(ctx context.Context) error {
		_, err := g.auth.Authenticate(ctx, token)
		return err
	})
}

// socket 是以 WebSocket 傳輸的 Conn。
type socket struct{ *websocket.Conn }

func (s socket) Read(ctx context.Context) ([]byte, error) {
	kind, data, err := s.Conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	if kind != websocket.MessageText {
		return nil, errors.Join(errors.New("只接受文字訊息"), s.Close(StatusUnsupportedData, "只接受文字訊息"))
	}
	return data, nil
}

func (s socket) Write(ctx context.Context, data []byte) error {
	if err := s.Conn.Write(ctx, websocket.MessageText, data); err != nil {
		return fmt.Errorf("寫入 WebSocket: %w", err)
	}
	return nil
}

func (s socket) Close(code int, reason string) error {
	return s.Conn.Close(websocket.StatusCode(code), reason)
}
