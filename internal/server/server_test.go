package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHandler(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   string
	}{
		{"健康檢查", http.MethodGet, "/healthz", http.StatusOK, `{"status":"ok"}`},
		{"方法不符", http.MethodPost, "/healthz", http.StatusMethodNotAllowed, ""},
		{"未知路徑", http.MethodGet, "/nope", http.StatusNotFound, ""},
		{"WebSocket 路由", http.MethodGet, "/ws", http.StatusTeapot, ""},
		{"開戰選項路由", http.MethodGet, "/api/battle/options", http.StatusAccepted, ""},
		{"帳號路由", http.MethodPost, "/api/login", http.StatusCreated, ""},
	}

	h := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d，want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantBody == "" {
				return
			}
			if got := rec.Body.String(); got != tt.wantBody {
				t.Fatalf("body = %q，want %q", got, tt.wantBody)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q", got)
			}
		})
	}
}

func TestRunShutdown(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
		finish  bool // 進行中的請求是否在期限內完成
		wantErr error
	}{
		{"等待進行中的請求完成", 5 * time.Second, true, nil},
		{"逾時強制中斷", 50 * time.Millisecond, false, context.DeadlineExceeded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatalf("listen: %v", err)
			}
			started := make(chan struct{})
			release := make(chan struct{})
			defer func() {
				if !tt.finish {
					close(release)
				}
			}()
			h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				close(started)
				<-release
				_, _ = io.WriteString(w, "done")
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			runErr := make(chan error, 1)
			go func() { runErr <- Run(ctx, ln, h, tt.timeout) }()

			reqErr := make(chan error, 1)
			go func() {
				resp, err := http.Get("http://" + ln.Addr().String())
				if err == nil {
					_, readErr := io.ReadAll(resp.Body)
					err = errors.Join(readErr, resp.Body.Close())
				}
				reqErr <- err
			}()

			<-started
			cancel()
			if tt.finish {
				close(release)
			}

			if err := <-runErr; !errors.Is(err, tt.wantErr) {
				t.Fatalf("Run err = %v，want %v", err, tt.wantErr)
			}
			if err := <-reqErr; (err == nil) != tt.finish {
				t.Fatalf("request err = %v，finish = %v", err, tt.finish)
			}
		})
	}
}

func TestRunServeError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	if err := ln.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	if err := Run(context.Background(), ln, NewHandler(http.NotFoundHandler(), http.NotFoundHandler(), http.NotFoundHandler()), time.Second); err == nil {
		t.Fatal("listener 已關閉時應回傳錯誤")
	}
}
