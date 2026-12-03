package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/gateway"
	"github.com/s9891326/swordspire/internal/storage/storagetest"
)

// TestLoginAndBattle 用真實資料庫走完註冊、登入、開戰、重新啟動、重複連線與登出。
func TestLoginAndBattle(t *testing.T) {
	url := storagetest.URL(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	gameContent, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	// start 模擬一次伺服器啟動。
	start := func() *httptest.Server {
		store, err := openStore(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		handler, ws := newHandler(gameContent, account.NewService(store, account.Options{}),
			account.NewCharacters(store, gameContent), handlerOptions{})
		srv := httptest.NewServer(handler)
		t.Cleanup(func() {
			ws.Close()
			srv.Close()
			store.Close()
		})
		return srv
	}
	srv := start()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	post := func(path, body string, want int) {
		t.Helper()
		resp, err := client.Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s = %d，want %d", path, resp.StatusCode, want)
		}
	}
	dial := func() (*websocket.Conn, error) {
		conn, _, err := websocket.Dial(ctx, srv.URL+"/ws", &websocket.DialOptions{HTTPClient: client})
		if err == nil {
			conn.SetReadLimit(1 << 20)
			t.Cleanup(func() { _ = conn.CloseNow() })
		}
		return conn, err
	}
	mustDial := func() *websocket.Conn {
		t.Helper()
		conn, err := dial()
		if err != nil {
			t.Fatal(err)
		}
		return conn
	}
	// wantSnapshot 確認下一則訊息是戰鬥快照。
	wantSnapshot := func(conn *websocket.Conn) {
		t.Helper()
		_, data, err := conn.Read(ctx)
		var m struct {
			Type string `json:"type"`
		}
		if err != nil || json.Unmarshal(data, &m) != nil || m.Type != "battle.snapshot" {
			t.Fatalf("回應 = %s %v", data, err)
		}
	}
	// battle 開一場戰鬥，確認收到快照。
	battle := func(conn *websocket.Conn) {
		t.Helper()
		request := `{"type":"battle.start","seq":1,"data":{}}`
		if err := conn.Write(ctx, websocket.MessageText, []byte(request)); err != nil {
			t.Fatal(err)
		}
		wantSnapshot(conn)
	}
	// wantClose 讀到連線關閉為止；持續讀取也讓客戶端回應關閉交握。
	wantClose := func(conn *websocket.Conn, status websocket.StatusCode) {
		t.Helper()
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				if got := websocket.CloseStatus(err); got != status {
					t.Fatalf("關閉狀態 = %v（%v），want %v", got, err, status)
				}
				return
			}
		}
	}

	if _, err := dial(); err == nil {
		t.Fatal("未登入不應能連線")
	}
	const alice = `{"username":"alice","password":"password-1"}`
	post("/api/register", alice, http.StatusCreated)
	post("/api/login", alice, http.StatusOK)
	post("/api/character", `{"name":"愛麗絲","weapon":"rapier"}`, http.StatusCreated)
	battle(mustDial())

	// 重新啟動後帳號與登入仍然存在。cookie 不分 port，沿用同一個 jar。
	srv = start()
	// 重新啟動並重新登入後角色仍在。
	post("/api/login", alice, http.StatusOK)
	resp, err := client.Get(srv.URL + "/api/character")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "愛麗絲") {
		t.Fatalf("角色 = %d %s %v", resp.StatusCode, body, err)
	}
	second := mustDial()
	battle(second)
	third := mustDial()
	wantClose(second, gateway.StatusReplaced)
	wantSnapshot(third) // 新連線接回進行中的戰鬥

	post("/api/logout", "", http.StatusNoContent)
	wantClose(third, gateway.StatusLoggedOut)
	if _, err := dial(); err == nil {
		t.Fatal("登出後不應能連線")
	}
}
