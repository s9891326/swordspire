// Package metrics 收集伺服器指標，以 Prometheus 文字格式輸出（NFR-07）。
//
// 只需要幾個計數與一個耗時分布，用標準函式庫即可。
package metrics

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
)

// tickBounds 是 tick 耗時分布的上界；NFR-06 的目標 20ms 是其中一格。
var tickBounds = [...]time.Duration{
	100 * time.Microsecond, 250 * time.Microsecond, 500 * time.Microsecond,
	time.Millisecond, 2500 * time.Microsecond, 5 * time.Millisecond, 10 * time.Millisecond,
	20 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond, 250 * time.Millisecond,
}

// Metrics 是伺服器的指標，零值可直接使用，可由多個 goroutine 同時呼叫。
type Metrics struct {
	rooms        atomic.Int64
	roomsStarted atomic.Int64
	connections  atomic.Int64
	// ticks 各格不累計，最後一格是超過所有上界的 tick。
	ticks   [len(tickBounds) + 1]atomic.Int64
	tickSum atomic.Int64 // 奈秒
}

// RoomStarted 記錄一個戰鬥房間開始執行。
func (m *Metrics) RoomStarted() {
	m.rooms.Add(1)
	m.roomsStarted.Add(1)
}

// RoomEnded 記錄一個戰鬥房間結束。
func (m *Metrics) RoomEnded() { m.rooms.Add(-1) }

// ConnOpened 記錄一條 WebSocket 連線建立。
func (m *Metrics) ConnOpened() { m.connections.Add(1) }

// ConnClosed 記錄一條 WebSocket 連線結束。
func (m *Metrics) ConnClosed() { m.connections.Add(-1) }

// ObserveTick 記錄一個戰鬥 tick 的處理時間。
func (m *Metrics) ObserveTick(d time.Duration) {
	i := 0
	for i < len(tickBounds) && d > tickBounds[i] {
		i++
	}
	m.ticks[i].Add(1)
	m.tickSum.Add(int64(d))
}

// ServeHTTP 輸出目前的指標。
func (m *Metrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	// 寫入失敗代表客戶端已斷線，無需處理。
	_ = m.write(w)
}

func (m *Metrics) write(w io.Writer) error {
	var out []byte
	single := func(name, kind, help string, v int64) {
		out = fmt.Appendf(out, "# HELP %s %s\n# TYPE %s %s\n%s %d\n", name, help, name, kind, name, v)
	}
	single("swordspire_battle_rooms", "gauge", "執行中的戰鬥房間數", m.rooms.Load())
	single("swordspire_battle_rooms_started_total", "counter", "啟動過的戰鬥房間數", m.roomsStarted.Load())
	single("swordspire_websocket_connections", "gauge", "進行中的 WebSocket 連線數", m.connections.Load())

	const tick = "swordspire_battle_tick_seconds"
	out = fmt.Appendf(out, "# HELP %s 戰鬥 tick 的處理時間，不含結算存檔\n# TYPE %s histogram\n", tick, tick)
	var count int64
	for i, bound := range tickBounds {
		count += m.ticks[i].Load()
		out = fmt.Appendf(out, "%s_bucket{le=%q} %d\n", tick, seconds(bound), count)
	}
	count += m.ticks[len(tickBounds)].Load()
	out = fmt.Appendf(out, "%s_bucket{le=\"+Inf\"} %d\n%s_sum %s\n%s_count %d\n",
		tick, count, tick, seconds(time.Duration(m.tickSum.Load())), tick, count)

	if _, err := w.Write(out); err != nil {
		return fmt.Errorf("輸出指標: %w", err)
	}
	return nil
}

func seconds(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'g', -1, 64) }
