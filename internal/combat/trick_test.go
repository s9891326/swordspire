package combat

import (
	"slices"
	"testing"
)

// trickster 的第一招帶花招；兩招冷卻都很長，方便看單次出招。bait 前搖 5、real 前搖 10。
func trickster(trick *Trick) Fighter {
	bait, real := move("bait", 100), move("real", 100)
	bait.Attack.Windup, real.Attack.Windup = 5, 10
	f := monster(bait, real)
	f.Moves = []Move{{SkillID: "bait", Weight: 1, Trick: trick}, {SkillID: "real", Weight: 1}}
	return f
}

// bait 在 tick 1 出招、預定 tick 6 判定；亂數固定 0 讓 AI 選第一招。
func TestTrickTiming(t *testing.T) {
	tests := []struct {
		name  string
		trick Trick
		at    Tick // 發動的 tick，0 表示不發動
		kind  EventKind
	}{
		{"假動作提前 1", Trick{Chance: 1, Lead: 1}, 5, EventFeinted},
		{"假動作提前到出招的下一 tick", Trick{Chance: 1, Lead: 4}, 2, EventFeinted},
		{"變招提前 2", Trick{Chance: 1, Lead: 2, Into: "real"}, 4, EventShifted},
		{"沒擲中", Trick{Chance: 0.5, Lead: 2}, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rng := &sequence{0, 0.5} // 選招、花招
			if tt.at != 0 {
				rng = &sequence{0, 0}
			}
			b := newAIBattle(t, testRules(), rng, testFighter("a", "players"), trickster(&tt.trick))
			events := run(b, 6, nil)
			for tick := Tick(1); tick <= 6; tick++ {
				for _, kind := range []EventKind{EventFeinted, EventShifted} {
					_, got := find(events[tick], kind, "m")
					if want := tick == tt.at && kind == tt.kind; got != want {
						t.Errorf("tick %d 的 %s = %v，預期 %v", tick, kind, got, want)
					}
				}
			}
			if _, hit := find(events[6], EventHit, "m"); hit != (tt.at == 0) {
				t.Errorf("原定判定 tick 命中 = %v", hit)
			}
		})
	}
}

// 假動作收招沒有硬直，同一 tick 就能接下一招。
func TestFeintThenAttacksImmediately(t *testing.T) {
	b := newAIBattle(t, testRules(), &sequence{0, 0}, testFighter("a", "players"), trickster(&Trick{Chance: 1, Lead: 1}))
	events := run(b, 5, nil)
	if got := kinds(events[5]); !slices.Equal(got, []EventKind{EventFeinted, EventReady, EventActionStarted}) {
		t.Fatalf("tick 5 事件 = %v", got)
	}
	if e, _ := started(events[5], "m"); e.SkillID != "real" {
		t.Errorf("接的招 = %q", e.SkillID)
	}
}

// 變招後的招式跑完整前搖、帶自己的預兆，且不受冷卻限制。
func TestShiftKeepsFullWindup(t *testing.T) {
	b := newAIBattle(t, testRules(), &sequence{0, 0}, testFighter("a", "players"), trickster(&Trick{Chance: 1, Lead: 2, Into: "real"}))
	b.byID["m"].readyAt["real"] = 1000
	b.byID["m"].readyAt["bait"] = 0
	// real 冷卻中，AI 只能選 bait。
	events := run(b, 14, nil)
	e, ok := started(events[4], "m")
	if !ok || e.SkillID != "real" || e.ImpactTick != 14 || e.TargetID != "a" || e.Telegraph != "real 預兆" {
		t.Fatalf("變招事件 = %+v", e)
	}
	if _, hit := find(events[14], EventHit, "m"); !hit {
		t.Errorf("tick 14 應命中，事件 = %v", kinds(events[14]))
	}
}

// 自動戰鬥角色對變出來的招重新決定防禦。
func TestShiftRetriggersAutoDefense(t *testing.T) {
	// 迴避率受 ReactionCap 限制為 0.75，亂數 0 必中。
	rng := fixed(0)
	b := autoBattle(t, rng, hero("a", ModeDefend, 0, 1, 0), hero("z", ModeAttack), trickster(&Trick{Chance: 1, Lead: 3, Into: "real"}))
	events := run(b, 13, nil)
	if _, ok := find(events[13], EventDodged, "m"); !ok {
		t.Errorf("變招的判定應被迴避，tick 13 事件 = %v", kinds(events[13]))
	}
}

func TestTrickValidation(t *testing.T) {
	tests := []struct {
		name  string
		trick Trick
	}{
		{"機率 0", Trick{Lead: 1}},
		{"機率超過 1", Trick{Chance: 1.1, Lead: 1}},
		{"提前量 0", Trick{Chance: 1}},
		{"變成不存在的招", Trick{Chance: 1, Lead: 1, Into: "ghost"}},
		{"變成自己", Trick{Chance: 1, Lead: 1, Into: "bait"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(testRules(), []Fighter{testFighter("a", "players"), trickster(&tt.trick)}, fixed(0.5)); err == nil {
				t.Error("應回傳錯誤")
			}
		})
	}
}
