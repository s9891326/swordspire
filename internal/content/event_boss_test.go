package content

import (
	"os"
	"testing"
	"time"
)

// 活動期間依台北時間判斷，含第一天與最後一天（MON-07）。
func TestEventBossWindow(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	e := c.Rules.EventBoss
	taipei := time.FixedZone("+08", 8*60*60)
	at := func(year int, month time.Month, day, hour, minute, second int) time.Time {
		return time.Date(year, month, day, hour, minute, second, 0, taipei).UTC()
	}
	tests := []struct {
		name string
		now  time.Time
		open bool
		day  string
	}{
		{"開放前一秒", at(2026, 12, 19, 23, 59, 59), false, "2026-12-19"},
		{"開放第一刻", at(2026, 12, 20, 0, 0, 0), true, "2026-12-20"},
		{"最後一秒", at(2026, 12, 31, 23, 59, 59), true, "2026-12-31"},
		{"結束後第一刻", at(2027, 1, 1, 0, 0, 0), false, "2027-01-01"},
		{"隔年同樣開放", at(2030, 12, 25, 12, 0, 0), true, "2030-12-25"},
		{"其他月份的同一日", at(2026, 11, 25, 12, 0, 0), false, "2026-11-25"},
	}
	for _, tt := range tests {
		if got := e.Open(tt.now); got != tt.open {
			t.Errorf("%s: Open = %v", tt.name, got)
		}
		if got := e.Day(tt.now); got != tt.day {
			t.Errorf("%s: Day = %q，want %q", tt.name, got, tt.day)
		}
	}
	var none *EventBoss
	if none.Open(at(2026, 12, 25, 0, 0, 0)) {
		t.Error("沒有設定活動時不應開放")
	}
}
