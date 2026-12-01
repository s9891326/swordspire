package combat

import (
	"os"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func testDefenses() Defenses {
	return Defenses{
		Dodge: &Reaction{Windup: 1, Window: 6, Recovery: 4, SPCost: 15},
		Parry: &Reaction{Windup: 1, Window: 4, Recovery: 6, SPCost: 8},
		Block: &Block{Windup: 1, Recovery: 3, DamageMultiplier: 0.3, SPDrain: 10, SPPerHit: 10, BreakRecovery: 20},
	}
}

func defender(id string) Fighter {
	f := testFighter(id, "players")
	f.Defenses = testDefenses()
	return f
}

// striker 是下指令後經過 windup 個 tick 判定的敵人。
func striker(id string, windup Tick) Fighter {
	f := testFighter(id, "monsters")
	f.BasicAttack.Windup = windup
	return f
}

func defend(actor string, kind CommandKind) Command {
	return Command{ActorID: actor, Kind: kind}
}

// run 推進到指定的 tick，commands 依 tick 下達，回傳各 tick 的事件。
func run(b *Battle, to Tick, commands map[Tick][]Command) map[Tick][]Event {
	events := map[Tick][]Event{}
	for b.Tick() < to {
		next := b.Tick() + 1
		events[next] = b.Step(commands[next]...)
	}
	return events
}

// 敵人固定在 tick 10 判定，改變防禦指令的 tick 來測窗口邊界。
func TestReactionWindowBoundaries(t *testing.T) {
	tests := []struct {
		name string
		kind CommandKind
		at   Tick
		want EventKind
	}{
		{"迴避：判定在窗口前一個 tick", CommandDodge, 10, EventHit},
		{"迴避：判定在窗口第一個 tick", CommandDodge, 9, EventDodged},
		{"迴避：判定在窗口最後一個 tick", CommandDodge, 4, EventDodged},
		{"迴避：判定在窗口後一個 tick", CommandDodge, 3, EventHit},
		{"招架：判定在窗口前一個 tick", CommandParry, 10, EventHit},
		{"招架：判定在窗口第一個 tick", CommandParry, 9, EventParried},
		{"招架：判定在窗口最後一個 tick", CommandParry, 6, EventParried},
		{"招架：判定在窗口後一個 tick", CommandParry, 5, EventHit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBattle(t, fixed(0.5), defender("a"), striker("m", 9))
			events := run(b, 10, map[Tick][]Command{
				1:     {attack("m", "a")},
				tt.at: slices.Concat(pick(tt.at == 1, attack("m", "a")), []Command{defend("a", tt.kind)}),
			})
			got := events[10]
			i := slices.IndexFunc(got, func(e Event) bool { return e.ActorID == "m" && e.TargetID == "a" })
			if i < 0 || got[i].Kind != tt.want {
				t.Fatalf("事件 = %+v，預期 %q", got, tt.want)
			}
			wantHP := 100
			if tt.want == EventHit {
				wantHP = 74 // 全額傷害 26
			}
			if hp := state(t, b, "a").HP; hp != wantHP {
				t.Errorf("HP = %d，預期 %d", hp, wantHP)
			}
		})
	}
}

func pick(ok bool, c Command) []Command {
	if ok {
		return []Command{c}
	}
	return nil
}

func TestDodgeLifecycle(t *testing.T) {
	b := newBattle(t, fixed(0.5), defender("a"), testFighter("m", "monsters"))
	// tick 1 下指令：tick 2～7 為窗口，硬直 4 → tick 12 可行動（8 起硬直）。
	b.Step(defend("a", CommandDodge))
	if st := state(t, b, "a"); st.Phase != PhaseWindup || st.PhaseEnd != 2 || st.SP != 35 {
		t.Fatalf("tick 1 狀態 = %+v", st)
	}
	b.Step()
	if st := state(t, b, "a"); st.Phase != PhaseGuard || st.PhaseEnd != 8 {
		t.Fatalf("tick 2 狀態 = %+v", st)
	}
	advance(b, 8)
	if st := state(t, b, "a"); st.Phase != PhaseRecovery || st.PhaseEnd != 12 {
		t.Fatalf("tick 8 狀態 = %+v", st)
	}
	advance(b, 11)
	if got := kinds(b.Step()); !slices.Equal(got, []EventKind{EventReady}) {
		t.Fatalf("tick 12 事件 = %v", got)
	}
}

func TestDodgeEvadesEveryHitInWindow(t *testing.T) {
	m := testFighter("m", "monsters")
	m.Skills = []Skill{testSkill()} // tick 3、5、7 判定
	b := newBattle(t, fixed(0.5), defender("a"), m)
	events := run(b, 7, map[Tick][]Command{1: {use("m", "s", "a"), defend("a", CommandDodge)}})
	for _, tick := range []Tick{3, 5, 7} {
		if got := kinds(events[tick]); !slices.Equal(got, []EventKind{EventDodged}) {
			t.Errorf("tick %d 事件 = %v", tick, got)
		}
	}
	if got := state(t, b, "a").HP; got != 100 {
		t.Errorf("HP = %d", got)
	}
}

func TestParryBreaksAttacker(t *testing.T) {
	m := testFighter("m", "monsters")
	m.Skills = []Skill{testSkill()} // tick 3、5、7 判定
	b := newBattle(t, fixed(0.5), defender("a"), m)
	events := run(b, 3, map[Tick][]Command{1: {use("m", "s", "a"), defend("a", CommandParry)}})

	want := []Event{
		{Tick: 3, Kind: EventParried, ActorID: "m", TargetID: "a", Command: CommandSkill, SkillID: "s"},
		{Tick: 3, Kind: EventBroken, ActorID: "m", TargetID: "a"},
	}
	if !slices.Equal(events[3], want) {
		t.Fatalf("事件 = %+v", events[3])
	}
	if st := state(t, b, "m"); st.Phase != PhaseBroken || st.PhaseEnd != 33 || st.TargetID != "" {
		t.Fatalf("攻擊者狀態 = %+v", st)
	}
	if st := state(t, b, "a"); st.Phase != PhaseRecovery || st.PhaseEnd != 9 || st.HP != 100 {
		t.Fatalf("招架者狀態 = %+v", st)
	}
	// 破綻中仍會受擊，但不能行動；剩餘段數取消。
	events = run(b, 32, map[Tick][]Command{9: {attack("a", "m")}, 32: {attack("m", "a")}})
	if got := kinds(events[12]); !slices.Equal(got, []EventKind{EventHit}) {
		t.Fatalf("tick 12 事件 = %v", got)
	}
	if got := events[32][0].Reason; got != RejectBusy {
		t.Errorf("破綻最後一個 tick 的拒絕原因 = %q", got)
	}
	if got := state(t, b, "a").HP; got != 100 {
		t.Errorf("HP = %d，剩餘段數應取消", got)
	}
	events = run(b, 33, map[Tick][]Command{33: {attack("m", "a")}})
	if got := kinds(events[33]); !slices.Equal(got, []EventKind{EventReady, EventActionStarted}) {
		t.Errorf("tick 33 事件 = %v", got)
	}
}

func TestParryCoversSameTickHits(t *testing.T) {
	b := newBattle(t, fixed(0.5), defender("a"), striker("m", 2), striker("m2", 2), striker("m3", 3))
	events := run(b, 4, map[Tick][]Command{
		1: {attack("m", "a"), attack("m2", "a"), attack("m3", "a"), defend("a", CommandParry)},
	})
	want := []EventKind{EventParried, EventBroken, EventParried, EventBroken}
	if got := kinds(events[3]); !slices.Equal(got, want) {
		t.Fatalf("tick 3 事件 = %v", got)
	}
	// 招架成功後窗口關閉，下一個 tick 的判定照常命中。
	if got := kinds(events[4]); !slices.Equal(got, []EventKind{EventHit}) {
		t.Fatalf("tick 4 事件 = %v", got)
	}
}

func TestParrySimultaneousDeath(t *testing.T) {
	m := striker("m", 2)
	m.MaxHP = 1
	// a2 先結算並擊敗 m；m 的判定同時成立，仍被招架但不進入破綻。
	a2 := testFighter("a2", "players")
	a2.BasicAttack.Windup = 2
	b := newBattle(t, fixed(0.5), a2, defender("a"), m)
	events := run(b, 3, map[Tick][]Command{1: {attack("a2", "m"), attack("m", "a"), defend("a", CommandParry)}})
	want := []EventKind{EventHit, EventDefeated, EventParried, EventBattleEnded}
	if got := kinds(events[3]); !slices.Equal(got, want) {
		t.Fatalf("事件 = %v", got)
	}
	if got := state(t, b, "m").Phase; got != PhaseDefeated {
		t.Errorf("階段 = %q", got)
	}
}

func TestBlockReducesDamageAndDrains(t *testing.T) {
	b := newBattle(t, fixed(0.5), defender("a"), striker("m", 4))
	events := run(b, 5, map[Tick][]Command{1: {defend("a", CommandBlock), attack("m", "a")}})
	e := events[5][0]
	if e.Kind != EventHit || !e.Blocked || e.Damage != 8 { // 26 × 0.3 = 7.8
		t.Fatalf("事件 = %+v", e)
	}
	// tick 2～5 每 tick 消耗 1，命中消耗 10。
	if st := state(t, b, "a"); st.SP != 36 || st.HP != 92 || st.Phase != PhaseGuard || st.PhaseEnd != 0 {
		t.Fatalf("狀態 = %+v", st)
	}
	events = run(b, 6, map[Tick][]Command{6: {defend("a", CommandRelease)}})
	if got := kinds(events[6]); !slices.Equal(got, []EventKind{EventGuardReleased}) {
		t.Fatalf("事件 = %v", got)
	}
	if st := state(t, b, "a"); st.Phase != PhaseRecovery || st.PhaseEnd != 9 || st.SP != 36 {
		t.Errorf("解除後狀態 = %+v", st)
	}
}

func TestGuardBreak(t *testing.T) {
	tests := []struct {
		name   string
		maxSP  int
		breaks Tick
		hit    bool // 破防的 tick 是否有判定
	}{
		{"持續消耗歸零", 3, 4, false},
		{"命中消耗歸零仍享有減傷", 12, 5, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := defender("a")
			a.MaxSP = tt.maxSP
			b := newBattle(t, fixed(0.5), a, striker("m", 4))
			events := run(b, tt.breaks-1, map[Tick][]Command{1: {defend("a", CommandBlock), attack("m", "a")}})
			if got := state(t, b, "a").Phase; got != PhaseGuard {
				t.Fatalf("破防前階段 = %q，事件 = %v", got, events)
			}
			got := b.Step()
			if i := slices.IndexFunc(got, func(e Event) bool { return e.Kind == EventGuardBroken }); i < 0 {
				t.Fatalf("事件 = %+v", got)
			}
			if tt.hit && (!got[0].Blocked || got[0].Damage != 8) {
				t.Errorf("命中事件 = %+v", got[0])
			}
			st := state(t, b, "a")
			if st.SP != 0 || st.Phase != PhaseRecovery || st.PhaseEnd != tt.breaks+20 {
				t.Errorf("狀態 = %+v", st)
			}
		})
	}
}

func TestDrainRemainderSurvivesRelease(t *testing.T) {
	a := defender("a")
	a.Defenses.Block.SPDrain = 5
	a.Defenses.Block.Recovery = 0
	b := newBattle(t, fixed(0.5), a, testFighter("m", "monsters"))
	// 兩次各維持 1 tick，合計仍扣 1 點。
	run(b, 6, map[Tick][]Command{
		1: {defend("a", CommandBlock)}, 3: {defend("a", CommandRelease)},
		4: {defend("a", CommandBlock)}, 6: {defend("a", CommandRelease)},
	})
	if got := state(t, b, "a").SP; got != 49 {
		t.Errorf("SP = %d，預期 49", got)
	}
}

func TestDefenseRejections(t *testing.T) {
	tests := []struct {
		name    string
		sp      int
		setup   []Command
		command Command
		want    RejectReason
	}{
		{"迴避 SP 差一點", 14, nil, defend("a", CommandDodge), RejectNoSP},
		{"迴避 SP 剛好", 15, nil, defend("a", CommandDodge), ""},
		{"招架 SP 差一點", 7, nil, defend("a", CommandParry), RejectNoSP},
		{"招架 SP 剛好", 8, nil, defend("a", CommandParry), ""},
		{"沒有 SP 不能格擋", 0, nil, defend("a", CommandBlock), RejectNoSP},
		{"行動中不能迴避", 50, []Command{attack("a", "m")}, defend("a", CommandDodge), RejectBusy},
		{"格擋中不能攻擊", 50, []Command{defend("a", CommandBlock)}, attack("a", "m"), RejectBusy},
		{"沒在格擋", 50, nil, defend("a", CommandRelease), RejectNotBlocking},
		{"格擋前搖中不能解除", 50, []Command{defend("a", CommandBlock)}, defend("a", CommandRelease), RejectNotBlocking},
		{"怪物不能迴避", 50, nil, defend("m", CommandDodge), RejectUnavailable},
		{"怪物不能招架", 50, nil, defend("m", CommandParry), RejectUnavailable},
		{"怪物不能格擋", 50, nil, defend("m", CommandBlock), RejectUnavailable},
		{"不存在的行動者", 50, nil, defend("x", CommandDodge), RejectUnknownActor},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := defender("a")
			a.MaxSP = tt.sp
			b := newBattle(t, fixed(0.5), a, testFighter("m", "monsters"))
			events := b.Step(append(tt.setup, tt.command)...)
			e := events[len(events)-1]
			if e.Reason != tt.want || e.TargetID != "" && tt.command.Kind.defensive() {
				t.Errorf("事件 = %+v，預期原因 %q", e, tt.want)
			}
		})
	}
}

// 專案附帶的防禦數值能用於戰鬥。
func TestProjectDefenses(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	rules := testRules()
	rules.BreakDuration = Tick(c.Rules.BreakDuration)
	a := testFighter("a", "players")
	a.Defenses = DefensesFromContent(c.Rules)
	if _, err := New(rules, []Fighter{a}, fixed(0.5)); err != nil {
		t.Fatal(err)
	}
	if a.Defenses.Parry.Window != 4 || rules.BreakDuration != 30 {
		t.Errorf("招架窗口 = %d、破綻 = %d，需求為 0.4 秒與 3 秒", a.Defenses.Parry.Window, rules.BreakDuration)
	}
}

func TestDefenseValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Rules, *Fighter)
	}{
		{"沒有破綻時間", func(r *Rules, _ *Fighter) { r.BreakDuration = 0 }},
		{"迴避沒有窗口", func(_ *Rules, f *Fighter) { f.Defenses.Dodge.Window = 0 }},
		{"招架沒有前搖", func(_ *Rules, f *Fighter) { f.Defenses.Parry.Windup = 0 }},
		{"招架消耗為負", func(_ *Rules, f *Fighter) { f.Defenses.Parry.SPCost = -1 }},
		{"格擋沒有破防硬直", func(_ *Rules, f *Fighter) { f.Defenses.Block.BreakRecovery = 0 }},
		{"格擋硬直為負", func(_ *Rules, f *Fighter) { f.Defenses.Block.Recovery = -1 }},
		{"格擋不耗 SP", func(_ *Rules, f *Fighter) { f.Defenses.Block.SPDrain = 0 }},
		{"格擋增傷", func(_ *Rules, f *Fighter) { f.Defenses.Block.DamageMultiplier = 1.1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, f := testRules(), defender("a")
			tt.change(&r, &f)
			if _, err := New(r, []Fighter{f}, fixed(0.5)); err == nil {
				t.Error("預期回傳錯誤")
			}
		})
	}
}
