package combat

import (
	"slices"
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// boss 是 HP 100、無防禦的怪物：第一階段只會 claw，後續階段由 phases 決定。
// 攻擊者 a 的普通攻擊每下造成 30 點傷害（rng 固定 0.5）。
func boss(phases []BossPhase, enrage *Enrage) Fighter {
	f := monster(move("claw", 0), move("roar", 0), move("slam", 0))
	f.MaxHP, f.Defense = 100, 0
	f.Moves = []Move{{SkillID: "claw", Weight: 1}}
	f.Phases, f.Enrage = phases, enrage
	return f
}

func bossHero() Fighter {
	f := testFighter("a", "players")
	f.MaxHP = 1000
	return f
}

// fightUntil 讓 a 每次可行動就普通攻擊 m，推進到 to，回傳所有事件。
func fightUntil(b *Battle, to Tick) []Event {
	var events []Event
	for b.Tick() < to {
		var cmds []Command
		if st, _ := b.State("a"); st.Phase == PhaseReady {
			cmds = append(cmds, attack("a", "m"))
		}
		events = append(events, b.Step(cmds...)...)
	}
	return events
}

func ofKind(events []Event, kind EventKind) []Event {
	var out []Event
	for _, e := range events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func roarPhase(below float64, line string) BossPhase {
	return BossPhase{HPBelow: below, Moves: []Move{{SkillID: "roar", Weight: 1}}, Line: line}
}

func TestPhaseTransitions(t *testing.T) {
	two := []BossPhase{
		{HPBelow: 0.7, Moves: []Move{{SkillID: "roar", Weight: 1}}, Line: "二階段"},
		{HPBelow: 0.4, Moves: []Move{{SkillID: "slam", Weight: 1}}, Line: "三階段"},
	}
	tests := []struct {
		name       string
		phases     []BossPhase
		heroAttack int // 0 表示預設，每下 30 點
		want       []int
		wantLines  []string
	}{
		// 每下 30：HP 70、40、10。HP 剛好等於門檻就換階段。
		{"HP 等於門檻", two, 0, []int{2, 3}, []string{"二階段", "三階段"}},
		{"一次跨過兩個門檻", two, 80, []int{3}, []string{"三階段"}},
		{"只有一個階段", two[:1], 0, []int{2}, []string{"二階段"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := bossHero()
			if tt.heroAttack > 0 {
				h.Attack = tt.heroAttack
			}
			b := newBattle(t, fixed(0.5), h, boss(tt.phases, nil))
			var got []int
			var lines []string
			for _, e := range ofKind(fightUntil(b, 60), EventPhaseChanged) {
				got, lines = append(got, e.Phase), append(lines, e.Line)
			}
			if !slices.Equal(got, tt.want) || !slices.Equal(lines, tt.wantLines) {
				t.Errorf("階段事件 = %v %v，預期 %v %v", got, lines, tt.want, tt.wantLines)
			}
		})
	}
}

func TestPhaseBoundaryExactHP(t *testing.T) {
	// 門檻 0.7 剛好在第一下命中後（HP 70）成立；門檻 0.69 要等第二下（HP 40）。
	for _, tt := range []struct {
		threshold float64
		hitIndex  int
	}{{0.7, 1}, {0.69, 2}} {
		b := newBattle(t, fixed(0.5), bossHero(), boss([]BossPhase{roarPhase(tt.threshold, "x")}, nil))
		hits, changedAt := 0, 0
		for b.Tick() < 40 {
			var cmds []Command
			if st, _ := b.State("a"); st.Phase == PhaseReady {
				cmds = append(cmds, attack("a", "m"))
			}
			for _, e := range b.Step(cmds...) {
				if e.Kind == EventHit && e.ActorID == "a" {
					hits++
				}
				if e.Kind == EventPhaseChanged {
					changedAt = hits
				}
			}
		}
		if changedAt != tt.hitIndex {
			t.Errorf("門檻 %v：第 %d 次命中時換階段，預期第 %d 次", tt.threshold, changedAt, tt.hitIndex)
		}
	}
}

func TestPhaseChangesMoveSet(t *testing.T) {
	b := newBattle(t, fixed(0.5), bossHero(), boss([]BossPhase{roarPhase(0.7, "x")}, nil))
	if b.PhaseOf("m") != 1 || b.PhaseOf("nobody") != 0 {
		t.Fatalf("起始階段 = %d", b.PhaseOf("m"))
	}
	events := fightUntil(b, 80)
	phaseTick := ofKind(events, EventPhaseChanged)[0].Tick
	used := map[string]bool{}
	for _, e := range ofKind(events, EventActionStarted) {
		if e.ActorID == "m" && e.Tick > phaseTick+10 { // 進行中的 claw 完成後才換招
			used[e.SkillID] = true
		}
	}
	if len(used) != 1 || !used["roar"] {
		t.Errorf("換階段後使用的招式 = %v，預期只有 roar", used)
	}
}

func TestPhaseNotTriggeredOnDefeat(t *testing.T) {
	h := bossHero()
	h.Attack = 200 // 一擊擊倒
	b := newBattle(t, fixed(0.5), h, boss([]BossPhase{roarPhase(0.5, "x")}, nil))
	if got := ofKind(fightUntil(b, 10), EventPhaseChanged); len(got) != 0 {
		t.Errorf("被擊敗的 BOSS 不應換階段：%+v", got)
	}
}

func TestEnrageBoundary(t *testing.T) {
	// claw 前搖 3：tick 1 出招、tick 4 判定；硬直 2，tick 6 再出招、tick 9 判定。
	// 傷害：(20 + 5×2) − 防禦 4 = 26；狂暴 ×2 → 60 − 4 = 56。
	tests := []struct {
		name  string
		after Tick
		want  []int
	}{
		{"時限在第一次判定之後一 tick", 5, []int{26, 56}},
		{"時限剛好是第一次判定的 tick", 4, []int{56, 56}},
		{"時限在第二次判定之後", 10, []int{26, 26}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBattle(t, fixed(0.5), bossHero(), boss(nil, &Enrage{After: tt.after, Multiplier: 2, Line: "怒"}))
			var damage []int
			var enraged []Event
			for b.Tick() < 9 {
				for _, e := range b.Step() {
					switch {
					case e.Kind == EventHit && e.ActorID == "m":
						damage = append(damage, e.Damage)
					case e.Kind == EventEnraged:
						enraged = append(enraged, e)
					}
				}
			}
			if !slices.Equal(damage, tt.want) {
				t.Errorf("傷害 = %v，預期 %v", damage, tt.want)
			}
			if tt.after > 9 {
				if len(enraged) != 0 {
					t.Errorf("時限未到不應狂暴：%+v", enraged)
				}
			} else if len(enraged) != 1 || enraged[0].Tick != tt.after || enraged[0].Line != "怒" {
				t.Errorf("狂暴事件 = %+v", enraged)
			}
		})
	}
}

func TestEnrageOnlyOnce(t *testing.T) {
	b := newBattle(t, fixed(0.5), bossHero(), boss(nil, &Enrage{After: 1, Multiplier: 2}))
	n := 0
	for b.Tick() < 40 {
		n += len(ofKind(b.Step(), EventEnraged))
	}
	if n != 1 {
		t.Errorf("狂暴事件數 = %d，預期 1", n)
	}
}

func TestBossValidation(t *testing.T) {
	phase := func(below float64, skill string) BossPhase {
		return BossPhase{HPBelow: below, Moves: []Move{{SkillID: skill, Weight: 1}}}
	}
	tests := []struct {
		name   string
		mutate func(*Fighter)
		want   string
	}{
		{"門檻為 0", func(f *Fighter) { f.Phases = []BossPhase{phase(0, "roar")} }, "HP 門檻"},
		{"門檻為 1", func(f *Fighter) { f.Phases = []BossPhase{phase(1, "roar")} }, "HP 門檻"},
		{"門檻未遞減", func(f *Fighter) { f.Phases = []BossPhase{phase(0.5, "roar"), phase(0.5, "slam")} }, "第 3 階段"},
		{"階段沒有招式", func(f *Fighter) { f.Phases = []BossPhase{{HPBelow: 0.5}} }, "沒有招式"},
		{"階段招式不存在", func(f *Fighter) { f.Phases = []BossPhase{phase(0.5, "ghost")} }, "ghost"},
		{"階段招式重複", func(f *Fighter) {
			f.Phases = []BossPhase{{HPBelow: 0.5, Moves: []Move{{SkillID: "roar", Weight: 1}, {SkillID: "roar", Weight: 1}}}}
		}, "重複"},
		{"狂暴時限 0", func(f *Fighter) { f.Enrage = &Enrage{After: 0, Multiplier: 2} }, "狂暴"},
		{"狂暴倍率小於 1", func(f *Fighter) { f.Enrage = &Enrage{After: 5, Multiplier: 0.5} }, "狂暴"},
		{"沒有 AI 的參戰者有階段", func(f *Fighter) {
			*f = testFighter("m", "monsters")
			f.Phases = []BossPhase{phase(0.5, "roar")}
		}, "AI"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := boss(nil, nil)
			tt.mutate(&f)
			_, err := New(testRules(), []Fighter{bossHero(), f}, fixed(0.5))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v，預期包含 %q", err, tt.want)
			}
		})
	}
}

func TestNewClonesPhases(t *testing.T) {
	f := boss([]BossPhase{roarPhase(0.5, "x")}, &Enrage{After: 5, Multiplier: 2})
	b := newBattle(t, fixed(0.5), bossHero(), f)
	f.Phases[0].Moves[0].SkillID = "ghost"
	f.Enrage.Multiplier = 99
	if got := b.byID["m"].Phases[0].Moves[0].SkillID; got != "roar" || b.byID["m"].Enrage.Multiplier != 2 {
		t.Errorf("引擎內的階段設定被外部修改：%q", got)
	}
}

func TestMonsterFromContentPhases(t *testing.T) {
	skills := map[string]content.Skill{
		"claw": {ID: "claw", Windup: 3, Multiplier: 1}, "roar": {ID: "roar", Windup: 30, Multiplier: 1}, "slam": {ID: "slam", Windup: 5, Multiplier: 1},
	}
	m := content.Monster{
		ID: "king", Stats: content.Stats{HP: 100},
		Moves: []content.Move{{SkillID: "claw", Weight: 2, Telegraph: "爪"}, {SkillID: "slam", Weight: 1, Telegraph: "砸"}},
		Phases: []content.Phase{
			{HPBelow: 0.6, Line: "二", Moves: []content.Move{{SkillID: "roar", Weight: 1, Telegraph: "吼", Heavy: true}, {SkillID: "slam", Weight: 3, Telegraph: "砸"}}},
		},
		Enrage: &content.Enrage{After: 100, AttackMultiplier: 1.5, Line: "怒"},
	}
	f, err := MonsterFromContent(m, skills, "m", "monsters")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, s := range f.Skills {
		ids = append(ids, s.ID)
	}
	if !slices.Equal(ids, []string{"claw", "slam", "roar"}) {
		t.Errorf("劍技 = %v，各招式只該出現一次", ids)
	}
	wantMoves := []Move{{SkillID: "roar", Weight: 1}, {SkillID: "slam", Weight: 3}}
	if len(f.Phases) != 1 || !slices.Equal(f.Phases[0].Moves, wantMoves) || f.Phases[0].HPBelow != 0.6 || f.Phases[0].Line != "二" {
		t.Errorf("階段 = %+v", f.Phases)
	}
	if f.Enrage == nil || *f.Enrage != (Enrage{After: 100, Multiplier: 1.5, Line: "怒"}) {
		t.Errorf("狂暴 = %+v", f.Enrage)
	}
	if _, err := New(testRules(), []Fighter{bossHero(), f}, fixed(0.5)); err != nil {
		t.Errorf("轉換出的怪物應可進場：%v", err)
	}

	m.Phases[0].Moves[0].SkillID = "ghost"
	if _, err := MonsterFromContent(m, skills, "m", "monsters"); err == nil {
		t.Error("階段招式不存在應回傳錯誤")
	}
}
