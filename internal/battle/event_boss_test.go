package battle

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/content"
)

const oathbreaker = "frost_oathbreaker"

// 活動魔王在 4 人、赤斧犬人王推薦配置下，戰鬥長度 5～10 分鐘（MON-07）；兩個後續階段的門檻是 60% 與 25%。
func TestEventBossFightLength(t *testing.T) {
	c := towerContent(t)
	def := c.Monsters[oathbreaker]
	for seed := uint64(1); seed <= 5; seed++ {
		room, err := New(c, recommendedParty(c), rand.New(rand.NewPCG(seed, 1)), WithEventBoss())
		if err != nil {
			t.Fatal(err)
		}
		r, ticks := run(t, room)
		s := join(t, r, "brief")
		snapshot(t, s)
		n, won := 0, false
		for n = 1; n <= 20000; n++ {
			ticks <- time.Time{}
			flush(t, r)
			u := drain(t, s)
			if u.Phase != "" && u.Phase != string(PhaseFight) {
				won = u.Victory
				break
			}
		}
		t.Logf("seed %d: %d tick（%.1f 分鐘），過關 %v", seed, n, float64(n)/600, won)
		if !won || n < 3000 || n > 6000 {
			t.Errorf("seed %d: %d tick，過關 %v，want 過關且介於 3000 與 6000 tick", seed, n, won)
		}
	}
	if len(def.Phases) != 2 || def.Phases[0].HPBelow != 0.6 || def.Phases[1].HPBelow != 0.25 {
		t.Errorf("階段 = %+v", def.Phases)
	}
}

// 活動挑戰只打一關：勝利時獎勵一次結算並結束，不解鎖樓層、不計通過關卡；全滅沒有獎勵。
func TestEventBossRun(t *testing.T) {
	tests := []struct {
		name string
		hp   int
		hero int // 角色 HP
		won  bool
	}{
		{"擊倒", 1, 100000, true},
		{"全滅", 1_000_000, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := towerContent(t)
			m := c.Monsters[oathbreaker]
			m.Stats.HP = tt.hp
			c.Monsters[oathbreaker] = m
			rec := &recorder{}
			hero := strongHero(c, rec.settle)
			hero.HP = tt.hero
			if !tt.won {
				hero.Defense = 0
			}
			room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(1, 1)), WithEventBoss(), WithInstant())
			if err != nil {
				t.Fatal(err)
			}
			sub := room.Subscribe(PlayerID(0), "mixed")
			room, _ = run(t, room)
			<-room.Over()
			snap := snapshot(t, sub)
			if snap.Floor != content.EventFloor {
				t.Errorf("floor = %d", snap.Floor)
			}
			got := rec.all()
			if len(got) != 1 {
				t.Fatalf("保存 %d 次：%+v", len(got), got)
			}
			r := got[0]
			if r.EventKill != tt.won || r.Wiped == tt.won || r.Cleared != 0 || len(r.Unlocks) != 0 {
				t.Errorf("結算 = %+v", r)
			}
			want := 0
			if tt.won {
				want = 1
			}
			if r.Reward.Exp != 300*want || r.Reward.Coins != 200*want || len(r.Reward.Items) != 0 || r.Kills[oathbreaker] != want {
				t.Errorf("獎勵 = %+v 擊倒 %v", r.Reward, r.Kills)
			}
			if err := room.Continue(context.Background()); !errors.Is(err, ErrNotResting) && !errors.Is(err, ErrClosed) {
				t.Errorf("Continue = %v", err)
			}
		})
	}
}

// 活動魔王套用單人倍率與人數縮放。
func TestEventBossScaling(t *testing.T) {
	c := towerContent(t)
	for _, tt := range []struct{ members, hp int }{{1, 18200}, {4, 72800}} {
		heroes := recommendedParty(c)[:tt.members]
		room, err := New(c, heroes, rand.New(rand.NewPCG(1, 1)), WithEventBoss())
		if err != nil {
			t.Fatal(err)
		}
		if got := room.fighters[len(room.fighters)-1].MaxHP; got != tt.hp {
			t.Errorf("%d 人 HP = %d，want %d", tt.members, got, tt.hp)
		}
	}
}
