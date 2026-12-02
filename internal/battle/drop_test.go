package battle

import (
	"context"
	"maps"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/content"
)

// 同一場勝利中每位角色各自擲掉落、各自保存，每人收到自己的收穫。
func TestPartyDropsAreIndependent(t *testing.T) {
	c := projectContent(t)
	wolf := c.Monsters["gray_wolf"]
	wolf.Drops = []content.Drop{{ItemID: "wolf_pelt", Chance: 0.5}, {ItemID: "wolf_fang", Chance: 0.5}}
	c.Monsters["gray_wolf"] = wolf
	results := map[string]Result{}
	heroes := testParty(c, 6, results)
	for i := range heroes {
		save := heroes[i].Settle
		heroes[i].Settle = func(ctx context.Context, r Result) (Settlement, error) {
			s, err := save(ctx, r)
			for id, n := range r.Reward.Items {
				s.Items = append(s.Items, ItemGain{Name: id, Quantity: n})
			}
			return s, err
		}
	}
	room, err := New(c, heroes, rand.New(rand.NewPCG(3, 1)))
	if err != nil {
		t.Fatal(err)
	}
	subs := make([]*Subscriber, len(heroes))
	for i := range subs {
		subs[i] = room.Subscribe(PlayerID(i), content.StyleMixed)
	}
	r, ticks := run(t, room)
	for _, s := range subs {
		snapshot(t, s)
	}
	ends := make([]Update, len(subs))
	for n, ended := 0, false; !ended; n++ {
		if n > 6000 {
			t.Fatal("沒有分出勝負")
		}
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
				if u.Ended {
					ends[i], ended = u, true
				}
			}
		}
	}

	if !ends[0].Victory || len(results) != len(heroes) {
		t.Fatalf("勝利 = %v，結算 %d 次", ends[0].Victory, len(results))
	}
	different := false
	for i := range heroes {
		got := results[PlayerID(i)]
		different = different || !maps.Equal(got.Reward.Items, results["p1"].Reward.Items)
		if ends[i].Settlement == nil {
			t.Fatalf("%s 沒有結算", PlayerID(i))
		}
		own := map[string]int{}
		for _, item := range ends[i].Settlement.Items {
			own[item.Name] = item.Quantity
		}
		if !maps.Equal(own, got.Reward.Items) {
			t.Errorf("%s 收到 %v，保存 %v", PlayerID(i), own, got.Reward.Items)
		}
	}
	if !different {
		t.Errorf("所有人的掉落相同：%+v", results)
	}
}
