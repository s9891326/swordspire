package pipe

import (
	"errors"
	"io"
	"testing"

	"github.com/s9891326/swordspire/internal/gateway"
)

func TestPipe(t *testing.T) {
	codes := make(chan int, 2)
	pipe := func() *Pipe {
		return New(func([]byte) error { return nil }, func(code int, _ string) { codes <- code })
	}
	ctx := t.Context()

	p := pipe()
	p.Receive([]byte("一"))
	p.Receive([]byte("二"))
	for _, want := range []string{"一", "二"} {
		if got, err := p.Read(ctx); err != nil || string(got) != want {
			t.Fatalf("Read = %q（%v），want %q", got, err, want)
		}
	}
	p.Hangup()
	if _, err := p.Read(ctx); !errors.Is(err, io.EOF) {
		t.Errorf("離線後 Read = %v", err)
	}
	if p.Write(ctx, nil) == nil || p.Ping(ctx) == nil {
		t.Error("離線後仍能寫入")
	}
	_ = p.CloseNow()
	if len(codes) != 0 {
		t.Error("對方離線後不應再通知關閉")
	}

	p = pipe()
	p.Receive(make([]byte, maxMessage+1))
	if got := <-codes; got != gateway.StatusPolicyViolation {
		t.Errorf("過長時關閉碼 = %d", got)
	}
	p = pipe()
	for range maxQueued + 1 {
		p.Receive([]byte("x"))
	}
	if got := <-codes; got != gateway.StatusPolicyViolation {
		t.Errorf("積壓時關閉碼 = %d", got)
	}
}

// TestCore 走過建立角色、出戰、回城，確認收穫寫進存檔。
