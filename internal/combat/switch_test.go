package combat

import (
	"slices"
	"testing"
)

// switchFixture：a 招架 m（tick 1 攻擊、tick 4 判定），破綻自 tick 4 起到 tick 34 結束。
// ally 是 a 的隊友。回傳招架指令已排入的指令表。
func switchFixture(t *testing.T, change func(rules *Rules, a, ally, m *Fighter)) (*Battle, map[Tick][]Command) {
	t.Helper()
	rules := testRules()
	rules.SwitchSP = 20
	a, ally, m := defender("a"), defender("ally"), monster(move("claw", 0))
	m.Moves = nil
	m.BasicAttack = Attack{Type: "slash", Multiplier: 1, Windup: 3, Recovery: 2}
	m.MaxHP = 1000
	a.BasicAttack.Windup, ally.BasicAttack.Windup = 1, 1
	if change != nil {
		change(&rules, &a, &ally, &m)
	}
	b, err := New(rules, []Fighter{a, ally, m}, fixed(0.5))
	if err != nil {
		t.Fatal(err)
	}
	return b, map[Tick][]Command{
		1: {attack("m", "a")},
		3: {defend("a", CommandParry)},
	}
}

func hitBy(t *testing.T, events []Event, actor string) Event {
	t.Helper()
	i := slices.IndexFunc(events, func(e Event) bool { return e.Kind == EventHit && e.ActorID == actor })
	if i < 0 {
		t.Fatalf("沒有 %q 的命中：%+v", actor, events)
	}
	return events[i]
}

func switches(events []Event) []Event {
	return slices.DeleteFunc(slices.Clone(events), func(e Event) bool { return e.Kind != EventSwitched })
}

func TestSwitchDamageBoundaries(t *testing.T) {
	// 傷害：(20 + 5×2) × 1 − 4 = 26；切換 (30 × 1.5) − 4 = 41。
	tests := []struct {
		name     string
		actor    string
		impact   Tick
		wantHit  int
		switched bool
	}{
		{"破綻開始的同一 tick", "ally", 4, 26, false},
		{"破綻第一個 tick", "ally", 5, 41, true},
		{"破綻最後一個 tick", "ally", 33, 41, true},
		{"破綻結束的 tick", "ally", 34, 26, false},
		{"招架者自己", "a", 20, 26, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, commands := switchFixture(t, nil)
			at := tt.impact - 1
			commands[at] = append(commands[at], attack(tt.actor, "m"))
			events := run(b, tt.impact, commands)
			e := hitBy(t, events[tt.impact], tt.actor)
			if e.Damage != tt.wantHit || e.Switch != tt.switched {
				t.Errorf("傷害 %d、切換 %v，預期 %d、%v", e.Damage, e.Switch, tt.wantHit, tt.switched)
			}
			if got := len(switches(events[tt.impact])); got != map[bool]int{true: 1}[tt.switched] {
				t.Errorf("接手事件 %d 個", got)
			}
		})
	}
}

func TestSwitchFreesParrierOncePerBreak(t *testing.T) {
	// 招架者在 tick 4 結束時進入 6 tick 的硬直（到 tick 10）。
	b, commands := switchFixture(t, nil)
	commands[5] = []Command{attack("ally", "m")}
	events := run(b, 5, commands)
	if s := state(t, b, "a"); s.Phase != PhaseRecovery {
		t.Fatalf("接手前招架者階段 = %q", s.Phase)
	}
	before := state(t, b, "a").SP
	got := b.Step()
	events[6] = got
	if want := []EventKind{EventSwitched, EventReady, EventHit}; !slices.Equal(kinds(got)[:3], want) {
		t.Fatalf("事件 = %v，預期開頭 %v", kinds(got), want)
	}
	if e := got[0]; e.ActorID != "ally" || e.TargetID != "a" {
		t.Errorf("接手事件 = %+v", e)
	}
	// 上限 50、招架耗 8：回復 20 後不超過上限。
	if s := state(t, b, "a"); s.Phase != PhaseReady || s.SP != 50 || before >= 50 {
		t.Errorf("招架者 = %+v（接手前 SP %d）", s, before)
	}

	// 同一次破綻的下一次命中仍有加成，但不再接手。
	commands = map[Tick][]Command{9: {attack("ally", "m")}}
	events = run(b, 10, commands)
	if e := hitBy(t, events[10], "ally"); !e.Switch {
		t.Error("第二次命中應有切換加成")
	}
	if got := switches(events[10]); len(got) != 0 {
		t.Errorf("重複接手：%+v", got)
	}
}

func TestSwitchRestoresPartialSP(t *testing.T) {
	b, commands := switchFixture(t, func(r *Rules, a, _, _ *Fighter) { r.SwitchSP, a.MaxSP = 5, 50 })
	commands[5] = []Command{attack("ally", "m")}
	run(b, 5, commands)
	before := state(t, b, "a").SP
	b.Step()
	if got := state(t, b, "a").SP; got != before+5 {
		t.Errorf("SP = %d，預期 %d", got, before+5)
	}
}

func TestSwitchTransfersThreat(t *testing.T) {
	b, commands := switchFixture(t, func(r *Rules, _, _, m *Fighter) {
		r.ParryThreat = 50
		// 有招式的參戰者才記仇恨；權重招式放在冷卻外不影響指令。
		m.Skills = []Skill{{ID: "claw", Attack: m.BasicAttack, SPCost: 1}}
		m.Moves = []Move{{SkillID: "claw", Weight: 1}}
	})
	commands[5] = []Command{attack("ally", "m")}
	run(b, 5, commands)
	if got := b.Threat("m", "a"); got != 50 {
		t.Fatalf("招架仇恨 = %d，預期 50", got)
	}
	b.Step()
	if a, ally := b.Threat("m", "a"), b.Threat("m", "ally"); a != 0 || ally != 50+41 {
		t.Errorf("仇恨 a=%d ally=%d，預期 0、91", a, ally)
	}
}

func TestSwitchRulesValidation(t *testing.T) {
	for name, change := range map[string]func(*Rules){
		"倍率小於一": func(r *Rules) { r.SwitchMultiplier = 0.9 },
		"回復量為負": func(r *Rules) { r.SwitchSP = -1 },
	} {
		rules := testRules()
		change(&rules)
		if _, err := New(rules, []Fighter{testFighter("a", "players")}, fixed(0.5)); err == nil {
			t.Errorf("%s：預期錯誤", name)
		}
	}
}
