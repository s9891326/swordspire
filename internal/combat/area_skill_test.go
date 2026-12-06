package combat

import (
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// 角色的範圍劍技（CBT-24）：自動選招的分數與逐敵結算。

func TestSkillScore(t *testing.T) {
	tests := []struct {
		name    string
		skill   Skill
		enemies int
		want    float64
	}{
		{"單體忽略敵人數", skill("s", 3, 1, 10, 5), 3, 3},
		{"單體多段", skill("s", 1.6, 2, 10, 5), 3, 3.2},
		{"範圍一個敵人", areaSkill("a", 1.5, 1, 10, 5), 1, 1.5},
		{"範圍三個敵人", areaSkill("a", 1.5, 1, 10, 5), 3, 4.5},
		{"範圍多段", areaSkill("a", 0.6, 2, 10, 5), 2, 2.4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.skill.score(tt.enemies); got < tt.want-1e-9 || got > tt.want+1e-9 {
				t.Errorf("score = %v，want %v", got, tt.want)
			}
		})
	}
}

func areaSkill(id string, multiplier float64, hits, cost int, windup Tick) Skill {
	s := skill(id, multiplier, hits, cost, windup)
	s.Attack.Area = true
	return s
}

func TestChooseAreaSkillByEnemyCount(t *testing.T) {
	a := hero("a", ModeAttack)
	a.MaxSP = 100
	a.Skills = []Skill{skill("single", 3, 1, 10, 8), areaSkill("sweep", 1.6, 1, 10, 8)}
	tests := []struct {
		name    string
		enemies []Fighter
		want    string
	}{
		{"一個敵人選單體", []Fighter{foe("m", 10)}, "single"},
		{"兩個敵人選範圍", []Fighter{foe("m", 10), foe("n", 10)}, "sweep"},
		{"三個敵人選範圍", []Fighter{foe("m", 10), foe("n", 10), foe("o", 10)}, "sweep"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, ok := choose(t, a, nil, tt.enemies...)
			if !ok || c.Kind != CommandSkill || c.SkillID != tt.want {
				t.Errorf("指令 = %+v %v，want 劍技 %q", c, ok, tt.want)
			}
		})
	}
}

func TestChooseComboAreaSkillByEnemyCount(t *testing.T) {
	a := hero("a", ModeAttack)
	a.MaxSP = 100
	single, sweep := skill("single", 3, 1, 10, 8), areaSkill("sweep", 1.6, 1, 10, 8)
	single.ComboFrom, sweep.ComboFrom = []string{"first"}, []string{"first"}
	a.Skills = []Skill{single, sweep}
	for _, tt := range []struct {
		enemies []Fighter
		want    string
	}{{[]Fighter{foe("m", 10)}, "single"}, {[]Fighter{foe("m", 10), foe("n", 10)}, "sweep"}} {
		c, ok := choose(t, a, func(b *Battle) {
			b.rules.Combo = content.ComboRules{Window: 5, WindupMultiplier: 0.5}
			f := b.byID["a"]
			f.chain = chain{skillID: "first", end: 3}
			f.Phase, f.PhaseEnd = PhaseRecovery, 3
		}, tt.enemies...)
		if !ok || c.SkillID != tt.want {
			t.Errorf("%d 個敵人：指令 = %+v %v，want %q", len(tt.enemies), c, ok, tt.want)
		}
	}
}

func TestAreaSkillResolvesEachEnemy(t *testing.T) {
	a := testFighter("a", "players")
	a.Skills = []Skill{areaSkill("sweep", 1.5, 2, 10, 3)}
	a.Skills[0].Attack.HitInterval = 2
	m, n := testFighter("m", "monsters"), testFighter("n", "monsters")
	m.BasicAttack.Windup, m.BasicAttack.Interruptible = 10, true // 前搖中，會被打斷
	n.BasicAttack.Windup = 10
	b := newBattle(t, fixed(0.5), a, m, n)
	events := run(b, 12, map[Tick][]Command{
		1: {attack("m", "a")},
		2: {use("a", "sweep", "")},
	})

	var hits []string
	for tick := Tick(1); tick <= 12; tick++ {
		for _, e := range events[tick] {
			if e.ActorID == "a" && e.Kind == EventHit {
				hits = append(hits, e.TargetID)
				if e.Tick != 5 && e.Tick != 7 {
					t.Errorf("判定 tick = %d，want 5 或 7", e.Tick)
				}
			}
		}
	}
	if want := []string{"m", "n", "m", "n"}; !slices.Equal(hits, want) {
		t.Errorf("命中 = %v，want %v", hits, want)
	}
	if got := kinds(events[5]); !slices.Contains(got, EventInterrupted) {
		t.Errorf("前搖中的 m 應被打斷：%v", got)
	}
	for _, id := range []string{"m", "n"} {
		if hp := state(t, b, id).HP; hp >= 100 {
			t.Errorf("%s HP = %d，應受傷", id, hp)
		}
	}
	if state(t, b, "m").HP != state(t, b, "n").HP {
		t.Error("相同條件的兩個敵人受到的傷害應相同")
	}
}

func TestAreaSkillAppliesStatusPerEnemy(t *testing.T) {
	a := testFighter("a", "players")
	sweep := areaSkill("sweep", 1, 1, 10, 3)
	sweep.Attack.Inflict, sweep.Attack.InflictChance = content.StatusStun, 1
	a.Skills = []Skill{sweep}
	b := statusBattle(t, a, testFighter("m", "monsters"), testFighter("n", "monsters"))
	run(b, 8, map[Tick][]Command{1: {use("a", "sweep", "")}})
	for _, id := range []string{"m", "n"} {
		if got := state(t, b, id).Phase; got != PhaseStunned {
			t.Errorf("%s 狀態 = %v，want 暈眩", id, got)
		}
	}
}
