package battle

import (
	"context"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/combat"
)

// 這趟結束時全隊看到相同的統計，與引擎事件和分次保存的內容一致。
func TestRunStats(t *testing.T) {
	c := projectContent(t)
	var saved [2]combat.Tally
	var cleared [2][]int
	heroes := []Hero{testHero(c, "rapier"), testHero(c, "great_axe")}
	for i := range heroes {
		heroes[i].Settle = func(_ context.Context, res Result) (Settlement, error) {
			saved[i] = res.Tally
			if res.Cleared > 0 {
				cleared[i] = append(cleared[i], res.Cleared)
			}
			return Settlement{}, nil
		}
	}
	room, err := New(c, heroes, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	// 保存在回城時再呼叫一次（沒有戰鬥統計），先記下過關那次。
	var stage [2]combat.Tally
	for range 6000 {
		room.step(context.Background())
		if room.phase != PhaseFight {
			stage = saved
			break
		}
	}
	if room.phase != PhaseRest {
		t.Fatalf("階段 = %v", room.phase)
	}
	if u := room.update(PlayerID(0), room.states(), nil); u.Stats != nil {
		t.Error("結束前不應附戰後統計")
	}
	room.leave(context.Background(), true)

	first := room.update(PlayerID(0), room.states(), nil).Stats
	if !slices.Equal(first, room.update(PlayerID(1), room.states(), nil).Stats) || len(first) != 2 {
		t.Fatalf("統計 = %+v", first)
	}
	tallies := combat.Tallies(room.events)
	for i, s := range first {
		want := tallies[PlayerID(i)]
		got := combat.Tally{Damage: s.Damage, Taken: s.Taken, Parries: s.Parries, Switches: s.Switches}
		if got != want || got != stage[i] || got.Damage == 0 {
			t.Errorf("%s 統計 = %+v，事件 %+v，保存 %+v", s.ID, got, want, stage[i])
		}
		if !slices.Equal(cleared[i], []int{1}) {
			t.Errorf("%s 通過樓層 = %v", s.ID, cleared[i])
		}
	}
}

// 自動戰鬥只施放帶進場的劍技；沒有帶劍技時只用普通攻擊。
func TestOnlyEquippedSkills(t *testing.T) {
	c := projectContent(t)
	all := c.Weapons["rapier"].SkillIDs
	for _, tt := range []struct {
		name   string
		skills []string
	}{{"清空", nil}, {"只帶第二招", all[1:2]}} {
		t.Run(tt.name, func(t *testing.T) {
			used := map[string]bool{}
			for seed := range uint64(20) {
				hero := testHero(c, "rapier")
				hero.SkillIDs = tt.skills
				r, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(seed, 1)), WithFloor(1))
				if err != nil {
					t.Fatal(err)
				}
				for r.phase == PhaseFight && r.clock < 6000 {
					r.clock++
					r.step(context.Background())
				}
				for _, e := range r.events {
					if e.ActorID == PlayerID(0) && e.SkillID != "" {
						used[e.SkillID] = true
					}
				}
			}
			for id := range used {
				if !slices.Contains(tt.skills, id) {
					t.Errorf("施放了未配置的劍技 %s", id)
				}
			}
			if len(tt.skills) > 0 && len(used) == 0 {
				t.Error("配置的劍技沒有被使用")
			}
		})
	}
}
