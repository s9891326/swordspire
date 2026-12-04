package combat

import (
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func TestBattleEnds(t *testing.T) {
	tests := []struct {
		name    string
		defeat  []string
		winner  string
		ended   bool
		revived []string
	}{
		{name: "無人倒地"},
		{name: "只倒一名隊友", defeat: []string{"a"}},
		{name: "過關時倒地者起身", defeat: []string{"a", "wolf"}, winner: "players", ended: true, revived: []string{"a"}},
		{name: "全滅", defeat: []string{"a", "b"}, winner: "monsters", ended: true},
		{name: "同歸於盡", defeat: []string{"a", "b", "wolf"}, ended: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, c, wolf := hero("a", ModeAttack), hero("b", ModeAttack), foe("wolf", 5)
			a.Team, c.Team, wolf.Team = "players", "players", "monsters"
			a.MaxHP = 101
			rules := autoRules()
			rules.ReviveRatio = 0.3
			b := newAIBattle(t, rules, fixed(0.5), a, c, wolf)
			for _, id := range tt.defeat {
				b.byID[id].State = State{Phase: PhaseDefeated}
			}

			events := b.Step()
			winner, ended := b.Outcome()
			if winner != tt.winner || ended != tt.ended {
				t.Fatalf("Outcome = %q, %v", winner, ended)
			}
			var revived []string
			for _, e := range events {
				if e.Kind == EventRevived {
					revived = append(revived, e.ActorID)
					// 101 × 0.3 四捨五入。
					if s := state(t, b, e.ActorID); e.TargetHP != 30 || s.HP != 30 || s.Phase != PhaseReady {
						t.Errorf("起身事件 %+v，狀態 %+v", e, s)
					}
				}
			}
			if !reflect.DeepEqual(revived, tt.revived) {
				t.Errorf("起身 = %v，預期 %v", revived, tt.revived)
			}
			if !tt.ended {
				return
			}
			if last := events[len(events)-1]; last.Kind != EventBattleEnded || last.Team != tt.winner {
				t.Errorf("最後事件 = %+v", last)
			}
			for range 50 {
				for _, e := range b.Step() {
					if e.Kind == EventBattleEnded || e.Kind == EventRevived {
						t.Fatalf("結束事件重複：%+v", e)
					}
				}
			}
			if again, _ := b.Outcome(); again != tt.winner {
				t.Errorf("勝方改變為 %q", again)
			}
		})
	}
}

func TestReviveRatioValidation(t *testing.T) {
	rules := testRules()
	rules.ReviveRatio = 1.1
	if _, err := New(rules, nil, fixed(0)); err == nil {
		t.Error("比例超過 1 應回傳錯誤")
	}
}

func TestRewardAndHaul(t *testing.T) {
	wolf := content.Monster{
		Rewards: content.Rewards{Exp: 20, Coins: 7},
		Drops:   []content.Drop{{ItemID: "pelt", Chance: 0.6}, {ItemID: "fang", Chance: 0.25}},
	}
	got := RollReward([]content.Monster{wolf, wolf}, 1, fixed(0.25))
	want := Reward{Exp: 40, Coins: 14, Items: map[string]int{"pelt": 2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RollReward = %+v，預期 %+v", got, want)
	}
	seeded := func() Reward { return RollReward([]content.Monster{wolf, wolf, wolf}, 1, rand.New(rand.NewPCG(1, 2))) }
	if !reflect.DeepEqual(seeded(), seeded()) {
		t.Error("相同亂數的收穫不同")
	}

	var h Haul
	h.Add(got)
	h.Add(Reward{Coins: 1, Items: map[string]int{"pelt": 1, "fang": 1}})
	if want := (Haul{Coins: 15, Items: map[string]int{"pelt": 3, "fang": 1}}); !reflect.DeepEqual(h, want) {
		t.Fatalf("Haul = %+v，預期 %+v", h, want)
	}
	if want := (Haul{Coins: 7, Items: map[string]int{}}); !reflect.DeepEqual(h.AfterWipe(), want) {
		t.Errorf("AfterWipe = %+v，預期 %+v", h.AfterWipe(), want)
	}
}
