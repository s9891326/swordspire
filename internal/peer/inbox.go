package peer

import "sync"

// inbox 是沒有上限的先進先出佇列，讓不可阻塞的事件交給一個 goroutine 依序處理。
type inbox struct {
	mu     sync.Mutex
	queue  []frame
	closed bool
	wake   chan struct{}
}

func newInbox() *inbox { return &inbox{wake: make(chan struct{}, 1)} }

func (b *inbox) put(f frame) {
	b.mu.Lock()
	if !b.closed {
		b.queue = append(b.queue, f)
	}
	b.mu.Unlock()
	b.signal()
}

func (b *inbox) close() {
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	b.signal()
}

func (b *inbox) signal() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// next 等待下一則訊息；關閉而且已全部取出時 ok 為 false。只由一個 goroutine 呼叫。
func (b *inbox) next() (f frame, ok bool) {
	for {
		b.mu.Lock()
		if len(b.queue) > 0 {
			f = b.queue[0]
			b.queue = b.queue[1:]
			b.mu.Unlock()
			return f, true
		}
		closed := b.closed
		b.mu.Unlock()
		if closed {
			return frame{}, false
		}
		<-b.wake
	}
}
