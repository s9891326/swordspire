package combat

import (
	"os"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func testSkill() Skill {
	return Skill{
		ID: "s", SPCost: 20, Cooldown: 10,
		Attack: Attack{Type: content.Slash, Multiplier: 1, Windup: 2, Recovery: 2, Hits: 3, HitInterval: 2},
	}
}

func use(actor, skill, target string) Command {
	return Command{ActorID: actor, Kind: CommandSkill, SkillID: skill, TargetID: target}
}

// advance 空轉到指定的 tick。
func advance(b *Battle, to Tick) {
	for b.Tick() < to {
		b.Step()
	}
}

func TestMultiHitBoundaries(t *testing.T) {
	a := testFighter("a", "players")
	a.Skills = []Skill{testSkill()}
	b := newBattle(t, fixed(0.5), a, testFighter("m", "monsters"))

	// tick 1 下指令：前搖 2、三段間隔 2 → tick 3、5、7 判定；硬直 2 → tick 9 可行動。
	want := map[Tick][]EventKind{
		1: {EventActionStarted}, 3: {EventHit}, 5: {EventHit}, 7: {EventHit}, 9: {EventReady},
	}
	phases := []Phase{
		PhaseWindup, PhaseWindup, PhaseActive, PhaseActive, PhaseActive,
		PhaseActive, PhaseRecovery, PhaseRecovery, PhaseReady,
	}
	for i, phase := range phases {
		tick := Tick(i + 1)
		var commands []Command
		if tick == 1 {
			commands = []Command{use("a", "s", "m")}
		}
		events := b.Step(commands...)
		if got := kinds(events); !slices.Equal(got, want[tick]) {
			t.Fatalf("tick %d 事件 = %v，預期 %v", tick, got, want[tick])
		}
		for _, e := range events {
			if e.Kind != EventReady && (e.SkillID != "s" || e.Command != CommandSkill) {
				t.Errorf("事件沒有帶劍技資訊：%+v", e)
			}
		}
		if got := state(t, b, "a").Phase; got != phase {
			t.Fatalf("tick %d 階段 = %q，預期 %q", tick, got, phase)
		}
	}
	if got := state(t, b, "m").HP; got != 22 { // 每段 26
		t.Errorf("目標 HP = %d，預期 22", got)
	}
}

func TestMultiHitStopsWhenTargetDefeated(t *testing.T) {
	a := testFighter("a", "players")
	a.Skills = []Skill{testSkill()}
	m := testFighter("m", "monsters")
	m.MaxHP = 1
	b := newBattle(t, fixed(0.5), a, m, testFighter("m2", "monsters"))
	b.Step(use("a", "s", "m"))
	b.Step()
	if got, want := kinds(b.Step()), []EventKind{EventHit, EventDefeated}; !slices.Equal(got, want) {
		t.Fatalf("事件 = %v，預期 %v", got, want)
	}
	if got := state(t, b, "a"); got.Phase != PhaseRecovery || got.PhaseEnd != 5 {
		t.Errorf("狀態 = %+v", got)
	}
}

func TestMultiHitMissesWhenTargetDiesBetweenHits(t *testing.T) {
	a := testFighter("a", "players")
	a.Skills = []Skill{testSkill()}
	a2 := testFighter("a2", "players")
	m := testFighter("m", "monsters")
	m.MaxHP = 40 // 兩次命中即擊敗
	b := newBattle(t, fixed(0.5), a, a2, m)
	b.Step(use("a", "s", "m"))
	b.Step(attack("a2", "m")) // tick 5 判定
	advance(b, 4)
	want := []EventKind{EventHit, EventDefeated, EventMissed, EventBattleEnded}
	// a 在 tick 5 的第二段先結算並擊敗目標，a2 落空。
	if got := kinds(b.Step()); !slices.Equal(got, want) {
		t.Fatalf("事件 = %v，預期 %v", got, want)
	}
}

func TestCooldownBoundaries(t *testing.T) {
	s := testSkill()
	s.SPCost = 0
	tests := []struct {
		name string
		at   Tick
		want RejectReason
	}{
		{"冷卻結束前一個 tick", 10, RejectCooldown},
		{"冷卻結束", 11, ""},
		{"冷卻結束後一個 tick", 12, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := testFighter("a", "players")
			a.Skills = []Skill{s}
			m := testFighter("m", "monsters")
			m.MaxHP = 1000
			b := newBattle(t, fixed(0.5), a, m)
			b.Step(use("a", "s", "m"))
			if got := b.CooldownEnd("a", "s"); got != 11 {
				t.Fatalf("CooldownEnd = %d，預期 11", got)
			}
			advance(b, tt.at-1)
			events := b.Step(use("a", "s", "m"))
			if got := events[len(events)-1].Reason; got != tt.want {
				t.Errorf("tick %d 拒絕原因 = %q，預期 %q", tt.at, got, tt.want)
			}
			// 普通攻擊不受劍技冷卻影響。
			if b.CooldownEnd("a", "") != 0 || b.CooldownEnd("x", "s") != 0 {
				t.Error("不應有其他冷卻")
			}
		})
	}
}

func TestSkillRejections(t *testing.T) {
	costly := testSkill()
	costly.ID, costly.SPCost = "costly", 51
	exact := testSkill()
	exact.ID, exact.SPCost = "exact", 50

	tests := []struct {
		name  string
		skill string
		want  RejectReason
		sp    int
	}{
		{"沒有的劍技", "x", RejectUnknownSkill, 50},
		{"SP 差一點", "costly", RejectNoSP, 50},
		{"SP 剛好", "exact", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := testFighter("a", "players")
			a.Skills = []Skill{costly, exact}
			b := newBattle(t, fixed(0.5), a, testFighter("m", "monsters"))
			e := b.Step(use("a", tt.skill, "m"))[0]
			if e.Reason != tt.want || e.SkillID != tt.skill {
				t.Errorf("事件 = %+v，預期原因 %q", e, tt.want)
			}
			if got := state(t, b, "a").SP; got != tt.sp {
				t.Errorf("SP = %d，預期 %d", got, tt.sp)
			}
			if tt.want != "" && b.CooldownEnd("a", tt.skill) != 0 {
				t.Error("被拒絕的指令不應開始冷卻")
			}
		})
	}
}

func TestSPRegen(t *testing.T) {
	rules := testRules()
	rules.SPRegenIdle, rules.SPRegenBusy = 8, 3
	s := testSkill()
	s.SPCost, s.Attack.Windup, s.Attack.Hits = 50, 30, 1
	a := testFighter("a", "players")
	a.Skills = []Skill{s}
	b, err := New(rules, []Fighter{a, testFighter("m", "monsters")}, fixed(0.5))
	if err != nil {
		t.Fatal(err)
	}
	sp := func() int { return state(t, b, "a").SP }

	b.Step(use("a", "s", "m")) // tick 1 起前搖，行動中回復
	advance(b, 10)
	if sp() != 3 {
		t.Fatalf("行動中 10 tick 後 SP = %d，預期 3", sp())
	}
	advance(b, 32) // tick 31 判定，硬直到 33
	if sp() != 9 { // 32 × 3 / 10
		t.Fatalf("tick 32 SP = %d，預期 9", sp())
	}
	advance(b, 42) // tick 33 起可行動：(6 + 10 × 8) / 10 = 再回 8 點
	if sp() != 17 {
		t.Fatalf("可行動 10 tick 後 SP = %d，預期 17", sp())
	}
	advance(b, 200)
	if sp() != 50 {
		t.Errorf("SP = %d，不應超過上限 50", sp())
	}
}

func TestInterrupt(t *testing.T) {
	tests := []struct {
		name          string
		windup        Tick // 被打方的前搖；攻擊方固定在 tick 4 判定
		interruptible bool
		interrupted   bool
	}{
		{"可打斷且仍在前搖", 4, true, true}, // 被打方 tick 5 判定
		{"同一 tick 判定不打斷", 3, true, false},
		{"不可打斷", 10, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := testSkill()
			s.Attack.Windup, s.Attack.Hits, s.Attack.Interruptible = tt.windup, 1, tt.interruptible
			m := testFighter("m", "monsters")
			m.Skills = []Skill{s}
			b := newBattle(t, fixed(0.5), testFighter("a", "players"), m)
			b.Step(attack("a", "m"), use("m", "s", "a"))
			advance(b, 3)
			events := b.Step()
			got := slices.Contains(kinds(events), EventInterrupted)
			if got != tt.interrupted {
				t.Fatalf("事件 = %+v，預期打斷 = %v", events, tt.interrupted)
			}
			if !tt.interrupted {
				advance(b, 20)
				if state(t, b, "a").HP == 100 {
					t.Error("未被打斷的招式應命中")
				}
				return
			}
			want := Event{Tick: 4, Kind: EventInterrupted, ActorID: "m", TargetID: "a", Command: CommandSkill, SkillID: "s"}
			if events[1] != want {
				t.Errorf("事件 = %+v，預期 %+v", events[1], want)
			}
			if st := state(t, b, "m"); st.Phase != PhaseRecovery || st.PhaseEnd != 6 || st.TargetID != "" {
				t.Errorf("狀態 = %+v", st)
			}
			// SP 與冷卻不退還。
			if state(t, b, "m").SP != 30 || b.CooldownEnd("m", "s") != 11 {
				t.Error("被打斷不應退還 SP 或冷卻")
			}
			advance(b, 20)
			if got := state(t, b, "a").HP; got != 100 {
				t.Errorf("HP = %d，被打斷的招式不應命中", got)
			}
		})
	}
}

func TestNoInterruptBetweenHits(t *testing.T) {
	s := testSkill()
	s.Attack.Interruptible = true // tick 3、5、7 判定
	m := testFighter("m", "monsters")
	m.Skills = []Skill{s}
	b := newBattle(t, fixed(0.5), testFighter("a", "players"), m)
	b.Step(attack("a", "m"), use("m", "s", "a")) // a 在 tick 4 命中，m 正在兩段之間
	advance(b, 3)
	if got := kinds(b.Step()); !slices.Equal(got, []EventKind{EventHit}) {
		t.Fatalf("事件 = %v", got)
	}
}

// 專案附帶的每個招式都能用於戰鬥。
func TestProjectSkills(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	rules := testRules()
	rules.SPRegenIdle, rules.SPRegenBusy = c.Rules.SPRegenIdle, c.Rules.SPRegenBusy
	for id, def := range c.Skills {
		if def.Summon != nil { // 召喚招式沒有判定傷害，見 part_test.go
			continue
		}
		a := testFighter("a", "players")

		a.MaxSP, a.Skills = 100, []Skill{SkillFromContent(def)}
		m := testFighter("m", "monsters")
		m.MaxHP = 10000
		b, err := New(rules, []Fighter{a, m}, fixed(0.5))
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		events := b.Step(use("a", id, "m"))
		for range 100 {
			events = append(events, b.Step()...)
		}
		hits := 0
		for _, e := range events {
			if e.Kind == EventHit {
				hits++
			}
		}
		if hits != def.Hits {
			t.Errorf("%s 命中 %d 次，預期 %d", id, hits, def.Hits)
		}
	}
}

func TestSkillValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Rules, *Fighter)
	}{
		{"回復量為負", func(r *Rules, _ *Fighter) { r.SPRegenBusy = -1 }},
		{"行動中回復較快", func(r *Rules, _ *Fighter) { r.SPRegenBusy = 1 }},
		{"缺劍技 ID", func(_ *Rules, f *Fighter) { f.Skills[0].ID = "" }},
		{"劍技重複", func(_ *Rules, f *Fighter) { f.Skills = append(f.Skills, f.Skills[0]) }},
		{"SP 消耗為負", func(_ *Rules, f *Fighter) { f.Skills[0].SPCost = -1 }},
		{"冷卻為負", func(_ *Rules, f *Fighter) { f.Skills[0].Cooldown = -1 }},
		{"判定次數為負", func(_ *Rules, f *Fighter) { f.Skills[0].Attack.Hits = -1 }},
		{"多段沒有間隔", func(_ *Rules, f *Fighter) { f.Skills[0].Attack.HitInterval = 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, f := testRules(), testFighter("a", "players")
			f.Skills = []Skill{testSkill()}
			tt.change(&r, &f)
			if _, err := New(r, []Fighter{f}, fixed(0.5)); err == nil {
				t.Error("預期回傳錯誤")
			}
		})
	}
}
