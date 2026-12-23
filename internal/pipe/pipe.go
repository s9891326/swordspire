// Package pipe 把以事件收發訊息的通道（Worker 訊息、瀏覽器之間的連線）包裝成閘道的連線。
package pipe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/s9891326/swordspire/internal/gateway"
)

const (
	// maxMessage 是單則訊息的位元組上限，與伺服器版相同（NFR-03）。
	maxMessage = 4096
	// maxQueued 是尚未處理的訊息上限；超過代表對方送得太快。
	maxQueued = 64
)

// Pipe 是以事件收發訊息的 gateway.Conn。
type Pipe struct {
	send   func(data []byte) error
	closed func(code int, reason string)

	mu    sync.Mutex
	queue [][]byte
	ended bool
	ready chan struct{} // 有新訊息或已關閉
	done  chan struct{} // 已關閉
}

// New 建立 Pipe。send 送出一則訊息，不可阻塞；closed 在閘道這一端中斷連線時呼叫一次，
// 由 Hangup 結束時不呼叫。
func New(send func(data []byte) error, closed func(code int, reason string)) *Pipe {
	return &Pipe{send: send, closed: closed, ready: make(chan struct{}, 1), done: make(chan struct{})}
}

// Receive 交付對方送來的訊息，不會阻塞。過長或積壓太多時中斷連線。
func (p *Pipe) Receive(data []byte) {
	p.mu.Lock()
	over := len(data) > maxMessage || len(p.queue) >= maxQueued
	if !over && !p.ended {
		p.queue = append(p.queue, data)
	}
	p.mu.Unlock()
	if over {
		_ = p.Close(gateway.StatusPolicyViolation, "訊息過長或過於頻繁")
		return
	}
	p.wake()
}

// Hangup 表示對方已經離線。
func (p *Pipe) Hangup() { p.end() }

// Read 依序回傳收到的訊息；連線結束後回傳 io.EOF。
func (p *Pipe) Read(ctx context.Context) ([]byte, error) {
	for {
		p.mu.Lock()
		if p.ended {
			p.mu.Unlock()
			return nil, io.EOF
		}
		if len(p.queue) > 0 {
			data := p.queue[0]
			p.queue = p.queue[1:]
			p.mu.Unlock()
			return data, nil
		}
		p.mu.Unlock()
		select {
		case <-p.ready:
		case <-p.done:
		case <-ctx.Done():
			return nil, fmt.Errorf("等待訊息: %w", ctx.Err())
		}
	}
}

// Write 送出一則訊息。
func (p *Pipe) Write(_ context.Context, data []byte) error {
	select {
	case <-p.done:
		return errors.New("連線已結束")
	default:
		return p.send(data)
	}
}

// Ping 只確認連線尚未結束；離線由傳輸方式以 Hangup 通知。
func (p *Pipe) Ping(context.Context) error {
	select {
	case <-p.done:
		return errors.New("連線已結束")
	default:
		return nil
	}
}

// Close 中斷連線並告知對方原因。
func (p *Pipe) Close(code int, reason string) error {
	if p.end() {
		p.closed(code, reason)
	}
	return nil
}

// CloseNow 中斷連線。
func (p *Pipe) CloseNow() error { return p.Close(gateway.StatusGoingAway, "") }

// end 結束連線，回報這次呼叫是否為第一次。
func (p *Pipe) end() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ended {
		return false
	}
	p.ended = true
	p.queue = nil
	close(p.done)
	return true
}

func (p *Pipe) wake() {
	select {
	case p.ready <- struct{}{}:
	default:
	}
}

var _ gateway.Conn = (*Pipe)(nil)
