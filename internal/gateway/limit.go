package gateway

import "time"

// bucket 是權杖桶限流器，只供單一連線的讀取 goroutine 使用。
type bucket struct {
	rate   float64 // 每秒補充的權杖數
	burst  float64 // 權杖上限
	tokens float64
	last   time.Time
}

func newBucket(rate float64, burst int, now time.Time) *bucket {
	return &bucket{rate: rate, burst: float64(burst), tokens: float64(burst), last: now}
}

// allow 回報 now 時刻能否再收一則訊息。
func (b *bucket) allow(now time.Time) bool {
	if elapsed := now.Sub(b.last); elapsed > 0 {
		b.tokens = min(b.burst, b.tokens+elapsed.Seconds()*b.rate)
		b.last = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
