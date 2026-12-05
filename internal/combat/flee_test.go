package combat

import "testing"

func runner(hp int, after Tick) Fighter {
	f := testFighter("r", "monsters")
	f.MaxHP, f.FleeAfter = hp, after
	f.Skills = []Skill{{ID: "horn", Attack: testAttack(1, 500, 0)}}
	f.Moves = []Move{{SkillID: "horn", Weight: 1}}
	f.BasicAttack = Attack{}
	return f
}

func testAttack(mult float64, windup, recovery Tick) Attack {
	return Attack{Type: "pierce", Multiplier: mult, Windup: windup, Recovery: recovery}
}

func TestFlee(t *testing.T) {
	tests := []struct {
		name     string
		attackAt Tick // 玩家下致命一擊指令的 tick；判定在下一個 tick；0 表示不攻擊
		fled     bool
		endAt    Tick
	}{
		{name: "沒人打就在時限逃走", fled: true, endAt: 150},
		{name: "時限前一 tick 擊倒", attackAt: 148, endAt: 149},
		{name: "時限當 tick 的致命一擊算擊倒", attackAt: 149, endAt: 150},
		{name: "晚一 tick 落空", attackAt: 150, fled: true, endAt: 150},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hero := testFighter("a", "players")
			hero.BasicAttack = testAttack(100, 1, 0)
			b := newAIBattle(t, testRules(), fixed(0.5), hero, runner(10, 150))
			var end Tick
			var events []Event
			for tick := Tick(1); tick <= 200 && end == 0; tick++ {
				var commands []Command
				if tick == tt.attackAt {
					commands = append(commands, Command{ActorID: "a", Kind: CommandBasicAttack, TargetID: "r"})
				}
				got := b.Step(commands...)
				events = append(events, got...)
				if _, ended := b.Outcome(); ended {
					end = tick
				}
			}
			if winner, _ := b.Outcome(); winner != "players" || end != tt.endAt {
				t.Fatalf("勝方 %q 結束於 %d，want players 於 %d", winner, end, tt.endAt)
			}
			fled := false
			for _, e := range events {
				fled = fled || e.Kind == EventFled
			}
			if fled != tt.fled || b.Fled("r") != tt.fled {
				t.Errorf("逃跑事件 %v、Fled %v，want %v", fled, b.Fled("r"), tt.fled)
			}
			if tt.fled && b.Killer("r") != "" {
				t.Errorf("逃走不該有擊倒者：%q", b.Killer("r"))
			}
		})
	}
}

// 其他敵人倒下後，戰鬥要等會逃跑的敵人離場才結束。
func TestFleeKeepsBattleOpen(t *testing.T) {
	hero := testFighter("a", "players")
	hero.BasicAttack = testAttack(100, 1, 0)
	other := runner(10, 0)
	other.ID = "w"
	b := newAIBattle(t, testRules(), fixed(0.5), hero, other, runner(10, 20))
	b.Step(Command{ActorID: "a", Kind: CommandBasicAttack, TargetID: "w"})
	for tick := 2; tick < 20; tick++ {
		b.Step()
		if _, ended := b.Outcome(); ended {
			t.Fatalf("tick %d 就結束", tick)
		}
	}
	b.Step()
	if winner, ended := b.Outcome(); !ended || winner != "players" {
		t.Errorf("逃走後結果 = %q、%v", winner, ended)
	}
}

// 自動戰鬥角色先打會逃跑的敵人，即使牠的進場順序較後、HP 比例較高。
func TestFleeingTargetedFirst(t *testing.T) {
	wounded := &fighter{Fighter: Fighter{ID: "w", MaxHP: 100}, State: State{HP: 10, Phase: PhaseReady}}
	rare := &fighter{Fighter: Fighter{ID: "r", MaxHP: 100, FleeAfter: 150}, State: State{HP: 100, Phase: PhaseReady}}
	if got := priority([]*fighter{wounded, rare}); got != rare {
		t.Errorf("目標 = %s，want r", got.ID)
	}
	wounded.Phase = PhaseBroken
	if got := priority([]*fighter{wounded, rare}); got != wounded {
		t.Errorf("破綻中的敵人優先，目標 = %s", got.ID)
	}
}
