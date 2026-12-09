package battle

import (
	"context"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"
)

// 一趟結束時回報排行紀錄（WLD-16）。
func TestRunLog(t *testing.T) {
	c := projectContent(t)
	// deadly 的怪物打不倒，而且一擊就能打倒角色，用來穩定地全滅。
	deadly := projectContent(t)
	for id, m := range deadly.Monsters {
		m.Stats.HP, m.Stats.Attack = 1_000_000, 100_000
		deadly.Monsters[id] = m
	}
	for id, sk := range deadly.Skills {
		sk.Interruptible = false
		deadly.Skills[id] = sk
	}
	fist := (&Room{content: c}).fistView().Name
	weak := func(weapon string) Hero {
		h := testHero(c, weapon)
		h.HP, h.Attack, h.Defense = 1, 0, 0
		return h
	}
	named := strongHero(c, nil)
	named.Weapon = &HeroWeapon{EquipmentID: 7, Name: "赤紋細劍", Durability: 100, MaxDurability: 100}

	tests := []struct {
		name   string
		deadly bool
		heroes []Hero
		opts   []Option
		want   *RunLog // nil 代表不回報
	}{
		{
			name:   "過關後回城",
			heroes: []Hero{named},
			opts:   []Option{WithFloor(3)},
			want: &RunLog{Start: 3, Best: 3, End: 3, Members: []RunMember{
				{Name: "測試者", Weapon: "赤紋細劍", Kind: c.Weapons["rapier"].Name},
			}},
		},
		{
			name:   "全滅記倒下的關",
			deadly: true,
			heroes: []Hero{weak("rapier")},
			opts:   []Option{WithFloor(5)},
			want: &RunLog{Start: 5, End: 5, Wiped: true, Members: []RunMember{
				{Name: "測試者", Weapon: c.Weapons["rapier"].Name, Kind: c.Weapons["rapier"].Name},
			}},
		},
		{
			name:   "徒手記拳頭",
			deadly: true,
			heroes: []Hero{weak("")},
			want:   &RunLog{Start: 1, End: 1, Wiped: true, Members: []RunMember{{Name: "測試者", Weapon: fist}}},
		},
		{
			name:   "限時活動不回報",
			deadly: true,
			heroes: []Hero{weak("rapier")},
			opts:   []Option{WithEventBoss()},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var mu sync.Mutex
			var logs []RunLog
			opts := append(slices.Clone(tt.opts), WithRunLog(func(_ context.Context, run RunLog) {
				mu.Lock()
				defer mu.Unlock()
				logs = append(logs, run)
			}))
			cc := c
			if tt.deadly {
				cc = deadly
			}
			room, err := New(cc, tt.heroes, rand.New(rand.NewPCG(3, 1)), opts...)
			if err != nil {
				t.Fatal(err)
			}
			r, ticks := run(t, room)
			playOut(t, r, ticks)
			mu.Lock()
			defer mu.Unlock()
			if tt.want == nil {
				if len(logs) != 0 {
					t.Fatalf("回報 = %+v，want 不回報", logs)
				}
				return
			}
			if len(logs) != 1 {
				t.Fatalf("回報 %d 次，want 1", len(logs))
			}
			got := logs[0]
			if got.Start != tt.want.Start || got.Best != tt.want.Best || got.End != tt.want.End || got.Wiped != tt.want.Wiped ||
				!slices.Equal(got.Members, tt.want.Members) {
				t.Errorf("紀錄 = %+v，want %+v", got, *tt.want)
			}
		})
	}
}

// playOut 推進到這一趟結束；進入整備點就回城。
func playOut(t *testing.T, r *Room, ticks chan time.Time) {
	t.Helper()
	ctx := context.Background()
	for range 20000 {
		ticks <- time.Time{}
		flush(t, r)
		select {
		case <-r.Over():
			return
		default:
		}
		var rest bool
		if err := r.call(ctx, func() { rest = r.phase == PhaseRest }); err != nil {
			t.Fatal(err)
		}
		if rest {
			if err := r.Return(ctx); err != nil {
				t.Fatal(err)
			}
			<-r.Over()
			return
		}
	}
	t.Fatal("這一趟沒有結束")
}
