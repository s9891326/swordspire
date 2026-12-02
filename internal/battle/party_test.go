package battle

import (
	"context"
	"math/rand/v2"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// testParty 是 n 位依序使用三種武器的角色，results 記錄各自的結算結果。
func testParty(c *content.Content, n int, results map[string]Result) []Hero {
	weapons := []string{"sword_shield", "rapier", "great_axe"}
	var mu sync.Mutex
	heroes := make([]Hero, n)
	for i := range heroes {
		id := PlayerID(i)
		heroes[i] = testHero(c, weapons[i%len(weapons)])
		heroes[i].Name = "隊員" + id
		heroes[i].Settle = func(_ context.Context, r Result) (Settlement, error) {
			mu.Lock()
			defer mu.Unlock()
			// 過關與回城各保存一次，結果累計起來才是整趟。
			acc := results[id]
			acc.Victory = r.Victory
			acc.Hits += r.Hits
			acc.Reward.Exp += r.Reward.Exp
			acc.Reward.Coins += r.Reward.Coins
			if acc.Reward.Items == nil {
				acc.Reward.Items = map[string]int{}
			}
			for item, n := range r.Reward.Items {
				acc.Reward.Items[item] += n
			}
			results[id] = acc
			return Settlement{Proficiency: r.Hits}, nil
		}
	}
	return heroes
}

func TestPartySharesEvents(t *testing.T) {
	c := projectContent(t)
	results := map[string]Result{}
	heroes := testParty(c, 3, results)
	heroes[2].Mode = combat.ModeDefend
	room, err := New(c, heroes, rand.New(rand.NewPCG(7, 1)))
	if err != nil {
		t.Fatal(err)
	}
	subs := make([]*Subscriber, len(heroes))
	for i := range heroes {
		subs[i] = room.Subscribe(PlayerID(i), content.StyleMixed)
	}
	r, ticks := run(t, room)

	for i, s := range subs {
		first := snapshot(t, s)
		if first.You != PlayerID(i) || first.Tick != 0 || len(first.Fighters) != 4 {
			t.Fatalf("快照 = %+v", first)
		}
		wolf := first.Fighters[3]
		if want := c.Monsters["gray_wolf"].Stats.HP * 3; wolf.MaxHP != want {
			t.Errorf("怪物 HP = %d，want %d", wolf.MaxHP, want)
		}
		if first.Fighters[2].Mode != string(combat.ModeDefend) {
			t.Errorf("模式 = %+v", first.Fighters[2])
		}
	}

	// 每個 tick 讀完所有訂閱者，避免緩衝塞滿。
	updates := make([][]Update, len(subs))
	for ended := false; !ended; {
		select {
		case ticks <- time.Time{}:
		case <-time.After(waitLimit):
			t.Fatal("房間沒有接收 tick")
		}
		flush(t, r)
		for i, s := range subs {
			for len(s.ch) > 0 {
				m := receive(t, s)
				if m.Type == TypeIntermission {
					continue
				}
				u := m.Data.(Update)
				if i == 0 {
					returnWhenResting(t, r, u)
				}
				updates[i] = append(updates[i], u)
				ended = ended || u.Ended
			}
		}
		if len(updates[0]) > 6000 {
			t.Fatal("沒有分出勝負")
		}
	}

	for i := range subs {
		end := updates[i][len(updates[i])-1]
		got, ok := results[PlayerID(i)]
		if !ok || end.Settlement == nil || !end.Settlement.Saved || end.Settlement.Proficiency != got.Hits {
			t.Errorf("%s 結算 = %+v，結果 %+v", PlayerID(i), end.Settlement, got)
		}
		// 除了各自的結算，所有人依相同順序收到相同內容。
		for j := range updates[i] {
			updates[i][j].Settlement = nil
		}
		if !reflect.DeepEqual(updates[i], updates[0]) {
			t.Errorf("%s 收到的事件與其他成員不同", PlayerID(i))
		}
	}
	if results["p3"].Hits != 0 || results["p1"].Hits == 0 {
		t.Errorf("命中段數 = %+v", results)
	}
}

// 沒有人訂閱時仍打完並結算，之後房間自行結束。
func TestUnwatchedRoomFinishes(t *testing.T) {
	c := projectContent(t)
	results := map[string]Result{}
	room, err := New(c, testParty(c, 2, results), rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	ticks := make(chan time.Time)
	go room.Run(context.Background(), ticks)
	for done := false; !done; {
		select {
		case ticks <- time.Time{}:
		case <-room.Done():
			done = true
		case <-time.After(waitLimit):
			t.Fatal("房間沒有結束")
		}
	}
	if len(results) != 2 {
		t.Errorf("結算 = %+v", results)
	}
}

// 任何人數的新角色隊伍都要能打贏縮放後的怪物。
func TestPartyCanWin(t *testing.T) {
	c := projectContent(t)
	for n := 1; n <= 6; n++ {
		wins, ticks := 0, 0
		for seed := range uint64(100) {
			results := map[string]Result{}
			heroes := testParty(c, n, results)
			for i := range heroes {
				heroes[i].SkillIDs = heroes[i].SkillIDs[:1]
			}
			r, err := New(c, heroes, rand.New(rand.NewPCG(seed, 1)))
			if err != nil {
				t.Fatal(err)
			}
			for range 6000 {
				r.step(context.Background())
				if _, ended := r.battle.Outcome(); ended {
					break
				}
			}
			if results["p1"].Victory {
				wins++
			}
			ticks += int(r.battle.Tick())
		}
		t.Logf("%d 人勝場 %d/100，平均 %d tick", n, wins, ticks/100)
		if wins < 90 {
			t.Errorf("%d 人隊伍 100 場只贏 %d 場", n, wins)
		}
	}
}
