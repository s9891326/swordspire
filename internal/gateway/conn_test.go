package gateway

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"sync"
	"testing"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
)

// memoryConn 是在記憶體中傳輸的 Conn。
type memoryConn struct {
	in, out chan []byte
	once    sync.Once
	closed  chan struct{}
	code    int // closed 關閉後才可讀取
}

func newMemoryConn() *memoryConn {
	return &memoryConn{in: make(chan []byte), out: make(chan []byte), closed: make(chan struct{})}
}

func (c *memoryConn) Read(ctx context.Context) ([]byte, error) {
	select {
	case data := <-c.in:
		return data, nil
	case <-c.closed:
		return nil, io.EOF
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *memoryConn) Write(ctx context.Context, data []byte) error {
	select {
	case c.out <- data:
		return nil
	case <-c.closed:
		return io.ErrClosedPipe
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *memoryConn) Ping(context.Context) error { return nil }

func (c *memoryConn) Close(code int, _ string) error {
	c.once.Do(func() { c.code = code; close(c.closed) })
	return nil
}

func (c *memoryConn) CloseNow() error { return c.Close(0, "") }

// TestServeConn 確認不經 WebSocket 也能打完一場戰鬥（WEB-02）。
func TestServeConn(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	g := New(c, newFakeAuth(), newFakeCharacters(c), Options{})
	t.Cleanup(g.Close)
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()

	identity := account.Identity{Account: account.Account{ID: 1}}
	conn := newMemoryConn()
	served := make(chan struct{})
	go func() { defer close(served); g.Serve(ctx, conn, identity) }()

	conn.in <- []byte(`{"type":"battle.start","seq":1,"data":{}}`)
	for ended := false; !ended; {
		var data []byte
		select {
		case data = <-conn.out:
		case <-ctx.Done():
			t.Fatal("沒有等到戰鬥結果")
		}
		var m message
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		switch m.Type {
		case typeError:
			t.Fatalf("收到錯誤：%s", m.Data)
		case battle.TypeIntermission:
			ended = true
		case battle.TypeEvents:
			var u battle.Update
			if err := json.Unmarshal(m.Data, &u); err != nil {
				t.Fatal(err)
			}
			ended = u.Ended
		}
	}

	// 同一帳號的新連線取代舊連線，並告知原因。
	next := newMemoryConn()
	replaced := make(chan struct{})
	go func() { defer close(replaced); g.Serve(ctx, next, identity) }()
	go func() {
		for {
			select {
			case <-next.out:
			case <-replaced:
				return
			}
		}
	}()
	drain(t, ctx, conn)
	if conn.code != StatusReplaced {
		t.Errorf("關閉碼 = %d，want %d", conn.code, StatusReplaced)
	}
	<-served
	_ = next.CloseNow()
	<-replaced
}

// drain 丟棄 conn 剩下的訊息直到它關閉。
func drain(t *testing.T, ctx context.Context, conn *memoryConn) {
	t.Helper()
	for {
		select {
		case <-conn.out:
		case <-conn.closed:
			return
		case <-ctx.Done():
			t.Fatal("連線沒有關閉")
		}
	}
}

func TestServeAfterClose(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	g := New(c, newFakeAuth(), newFakeCharacters(c), Options{})
	g.Close()
	conn := newMemoryConn()
	g.Serve(context.Background(), conn, account.Identity{Account: account.Account{ID: 1}})
	<-conn.closed
	if conn.code != StatusGoingAway {
		t.Errorf("關閉碼 = %d，want %d", conn.code, StatusGoingAway)
	}
}
