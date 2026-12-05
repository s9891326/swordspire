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
	"github.com/s9891326/swordspire/internal/storage/storagetest"
)

// TestFriends 用真實資料庫走完加好友、狀態、邀請組隊與刪除。
func TestFriends(t *testing.T) {
	url := storagetest.URL(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	gameContent, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := openStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	handler, ws := newHandler(gameContent, account.NewService(store, account.Options{}),
		account.NewCharacters(store, gameContent), handlerOptions{friends: account.NewFriends(store)})
	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		ws.Close()
		srv.Close()
		store.Close()
	})

	// call 送出請求並確認狀態碼，回傳內文。
	call := func(client *http.Client, method, path, body string, want int) string {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want {
			t.Fatalf("%s %s = %d %s %v，want %d", method, path, resp.StatusCode, data, err, want)
		}
		return string(data)
	}
	player := func(username, name string) (*http.Client, *websocket.Conn) {
		t.Helper()
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		client := &http.Client{Jar: jar}
		credentials := `{"username":"` + username + `","password":"password-1"}`
		call(client, "POST", "/api/register", credentials, http.StatusCreated)
		call(client, "POST", "/api/login", credentials, http.StatusOK)
		call(client, "POST", "/api/character", `{"name":"`+name+`","weapon":"rapier"}`, http.StatusCreated)
		conn, _, err := websocket.Dial(ctx, srv.URL+"/ws", &websocket.DialOptions{HTTPClient: client})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.CloseNow() })
		return client, conn
	}
	// want 讀下一則 WebSocket 訊息並確認種類。
	want := func(conn *websocket.Conn, typ string) string {
		t.Helper()
		_, data, err := conn.Read(ctx)
		var m struct {
			Type string `json:"type"`
		}
		if err != nil || json.Unmarshal(data, &m) != nil || m.Type != typ {
			t.Fatalf("回應 = %s %v，want %s", data, err, typ)
		}
		return string(data)
	}
	send := func(conn *websocket.Conn, text string) {
		t.Helper()
		if err := conn.Write(ctx, websocket.MessageText, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}

	call(http.DefaultClient, "GET", "/api/friends", "", http.StatusUnauthorized)
	alice, aliceWS := player("alice", "愛麗絲")
	bob, bobWS := player("bobby", "鮑伯")

	call(alice, "POST", "/api/friends/request", `{"name":"沒有人"}`, http.StatusNotFound)
	call(alice, "POST", "/api/friends/request", `{"name":"愛麗絲"}`, http.StatusBadRequest)
	body := call(alice, "POST", "/api/friends/request", `{"name":"鮑伯"}`, http.StatusOK)
	if !strings.Contains(body, `"outgoing":[{"name":"鮑伯"`) || strings.Contains(body, `"status"`) {
		t.Fatalf("送出後 = %s", body)
	}
	want(bobWS, "friend.changed")
	call(alice, "POST", "/api/friends/request", `{"name":"鮑伯"}`, http.StatusConflict)
	body = call(bob, "POST", "/api/friends/accept", `{"name":"愛麗絲"}`, http.StatusOK)
	if !strings.Contains(body, `"status":"town"`) {
		t.Fatalf("接受後 = %s", body)
	}
	want(aliceWS, "friend.changed")

	send(aliceWS, `{"type":"party.create","seq":1,"data":{}}`)
	want(aliceWS, "party.state")
	if body = call(bob, "GET", "/api/friends", "", http.StatusOK); !strings.Contains(body, `"status":"party"`) {
		t.Fatalf("組隊中 = %s", body)
	}
	send(aliceWS, `{"type":"friend.invite","seq":2,"data":{"name":"鮑伯"}}`)
	want(aliceWS, "friend.invited")
	if got := want(bobWS, "friend.invitation"); !strings.Contains(got, `"name":"愛麗絲"`) {
		t.Fatalf("邀請 = %s", got)
	}

	body = call(alice, "POST", "/api/friends/remove", `{"name":"鮑伯"}`, http.StatusOK)
	if !strings.Contains(body, `"friends":[]`) {
		t.Fatalf("刪除後 = %s", body)
	}
	want(bobWS, "friend.changed")
	send(aliceWS, `{"type":"friend.invite","seq":3,"data":{"name":"鮑伯"}}`)
	if got := want(aliceWS, "error"); !strings.Contains(got, "not_friends") {
		t.Fatalf("刪除後邀請 = %s", got)
	}
}
