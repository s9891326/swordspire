package battle

import (
	"context"
	"math/rand/v2"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// onlyEvent 讓每次過關都遇到 e。
func onlyEvent(t *testing.T, e content.StageEvent) *content.Content {
	t.Helper()
	c := projectContent(t)
	c.Rules.StageEventChance = 1
	c.Events = map[string]content.StageEvent{e.ID: e}
	return c
}

func TestStageEvents(t *testing.T) {
	chest := content.StageEvent{ID: "old_chest", Name: "寶箱", Kind: content.EventChest, Weight: 1, CoinsMin: 7, CoinsMax: 7,
		Drops: []content.Drop{{ItemID: "wolf_fang", Chance: 1}}}
	spring := content.StageEvent{ID: "clear_spring", Name: "清泉", Kind: content.EventSpring, Weight: 1, HPRatio: 1, SPRatio: 1}
	trap := content.StageEvent{ID: "loose_spikes", Name: "尖刺", Kind: content.EventTrap, Weight: 1, HPRatio: 1}

	for _, e := range []content.StageEvent{chest, spring, trap} {
		t.Run(e.ID, func(t *testing.T) {
			c := onlyEvent(t, e)
			rec := &recorder{}
			hero := strongHero(c, rec.settle)
			room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(5, 1)))
			if err != nil {
				t.Fatal(err)
			}
			r, ticks := run(t, room)
			s := join(t, r, content.StyleMixed)
			snapshot(t, s)
			_, im := toRest(t, r, ticks, s)
			got := im.Event
			if got == nil || got.Kind != string(e.Kind) {
				t.Fatalf("事件 = %+v", got)
			}
			// 重新接回整備點時仍看得到事件與帶到下一關的 HP / SP。
			again := join(t, r, content.StyleMixed)
			view := snapshot(t, again)
			me := view.Fighters[0]
			wolf := c.Monsters["gray_wolf"]
			switch e.Kind {
			case content.EventChest:
				if got.Coins != 7 || len(got.Items) != 1 || im.Haul.Coins != wolf.Rewards.Coins+7 {
					t.Errorf("寶箱 = %+v，收穫 = %+v", got, im.Haul)
				}
			case content.EventSpring:
				if me.HP != me.MaxHP || me.SP != me.MaxSP {
					t.Errorf("泉水後 HP %d/%d SP %d/%d", me.HP, me.MaxHP, me.SP, me.MaxSP)
				}
			case content.EventTrap:
				if me.HP != 1 || got.HP >= 0 {
					t.Errorf("陷阱後 HP = %d，變化 %d", me.HP, got.HP)
				}
			}
			found := false
			for _, line := range view.Lines {
				found = found || line.Tick == view.Tick
			}
			if !found {
				t.Error("戰報沒有事件的敘述")
			}

			if err := r.Return(context.Background()); err != nil {
				t.Fatal(err)
			}
			results := rec.all()
			if results[0].Kills["gray_wolf"] != 1 {
				t.Errorf("擊倒紀錄 = %v", results[0].Kills)
			}
			if back := results[len(results)-1]; back.Reward.Coins != im.Haul.Coins {
				t.Errorf("回城入帳 %d 晶幣，want %d", back.Reward.Coins, im.Haul.Coins)
			}

			// 回城後下一趟以滿 HP / SP 出發（WLD-06）。
			next, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(5, 1)))
			if err != nil {
				t.Fatal(err)
			}
			nr, _ := run(t, next)
			fresh := snapshot(t, join(t, nr, content.StyleMixed)).Fighters[0]
			if fresh.HP != hero.HP || fresh.SP != hero.SP {
				t.Errorf("下一趟 HP %d SP %d，want %d %d", fresh.HP, fresh.SP, hero.HP, hero.SP)
			}
		})
	}
}

// 沒有事件時整備點不附事件，也不取亂數。
func TestNoStageEvent(t *testing.T) {
	c := projectContent(t)
	c.Rules.StageEventChance = 0
	room, err := New(c, []Hero{strongHero(c, nil)}, rand.New(rand.NewPCG(5, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, content.StyleMixed)
	snapshot(t, s)
	if _, im := toRest(t, r, ticks, s); im.Event != nil {
		t.Errorf("事件 = %+v", im.Event)
	}
}
