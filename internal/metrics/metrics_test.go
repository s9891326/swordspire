package metrics

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMetrics(t *testing.T) {
	var m Metrics
	m.RoomStarted()
	m.RoomStarted()
	m.RoomEnded()
	m.ConnOpened()
	m.ConnOpened()
	m.ConnClosed()
	for _, d := range []time.Duration{50 * time.Microsecond, 20 * time.Millisecond, 20*time.Millisecond + 1, time.Second} {
		m.ObserveTick(d)
	}
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body := rec.Body.String()
	for _, line := range []string{
		"swordspire_battle_rooms 1",
		"swordspire_battle_rooms_started_total 2",
		"swordspire_websocket_connections 1",
		`swordspire_battle_tick_seconds_bucket{le="0.0001"} 1`,
		`swordspire_battle_tick_seconds_bucket{le="0.02"} 2`,
		`swordspire_battle_tick_seconds_bucket{le="0.05"} 3`,
		`swordspire_battle_tick_seconds_bucket{le="0.25"} 3`,
		`swordspire_battle_tick_seconds_bucket{le="+Inf"} 4`,
		"swordspire_battle_tick_seconds_count 4",
	} {
		if !strings.Contains(body, line+"\n") {
			t.Errorf("缺少 %q：\n%s", line, body)
		}
	}
}
