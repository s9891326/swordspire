package account

import (
	"context"
	"maps"
	"testing"
	"time"
)

// 每個角色每天第一次擊倒活動魔王取得活動獎勵，同一天再擊倒只有經驗與晶幣（MON-07）。
func TestEventKillDailyReward(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newCharacters(t)
	sheet, err := s.Create(ctx, 1, "小雪", "rapier")
	if err != nil {
		t.Fatal(err)
	}
	taipei := time.FixedZone("+08", 8*60*60)
	now := time.Date(2026, 12, 25, 0, 30, 0, 0, taipei)
	s.WithClock(func() time.Time { return now })
	revive, coins := sheet.Items["revive_crystal"], sheet.Coins
	steps := []struct {
		name  string
		after time.Duration
		first bool
	}{
		{"當天第一次", 0, true},
		{"同一天再擊倒", 23 * time.Hour, false}, // 台北時間 23:30，UTC 已跨過一次換日
		{"隔天", time.Hour, true},
	}
	crystals := 0
	for i, step := range steps {
		now = now.Add(step.after)
		p, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Coins: 200, EventKill: true})
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]int{}
		if step.first {
			want = map[string]int{"revive_crystal": 1, "frost_oath_crystal": 1}
			crystals++
		}
		if !maps.Equal(p.Bonus, want) {
			t.Errorf("%s: Bonus = %v，want %v", step.name, p.Bonus, want)
		}
		got, err := s.Get(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		if got.Items["frost_oath_crystal"] != crystals || got.Items["revive_crystal"] != revive+crystals || got.Coins != coins+200*(i+1) {
			t.Errorf("%s: 道具 %v 晶幣 %d", step.name, got.Items, got.Coins)
		}
	}
}
