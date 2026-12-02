package combat

import (
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// fixed 永遠回傳同一個亂數。
type fixed float64

func (f fixed) Float64() float64 { return float64(f) }

// 測試用數值；rng 回傳 0.5 時不暴擊、浮動為 1。
func testRules() Rules {
	return Rules{CriticalChance: 0.1, CriticalMultiplier: 1.5, WeaknessMultiplier: 1.25, VarianceMin: 0.95, VarianceMax: 1.05, BreakDuration: 30, SwitchMultiplier: 1.5}
}

func testFighter(id, team string) Fighter {
	return Fighter{
		ID: id, Team: team, MaxHP: 100, MaxSP: 50, Attack: 20, Strength: 5, Defense: 4,
		BasicAttack: Attack{Type: content.Slash, Multiplier: 1, Windup: 3, Recovery: 2},
	}
}

func newBattle(t *testing.T, rng Random, fighters ...Fighter) *Battle {
	t.Helper()
	b, err := New(testRules(), fighters, rng)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func attack(actor, target string) Command {
	return Command{ActorID: actor, Kind: CommandBasicAttack, TargetID: target}
}

func kinds(events []Event) []EventKind {
	var out []EventKind
	for _, e := range events {
		out = append(out, e.Kind)
	}
	return out
}

func state(t *testing.T, b *Battle, id string) State {
	t.Helper()
	s, ok := b.State(id)
	if !ok {
		t.Fatalf("找不到 %q", id)
	}
	return s
}

func TestDamage(t *testing.T) {
	base := DamageInput{WeaponAttack: 20, Strength: 5, Multiplier: 1, Affinity: 1, Break: 1, Critical: 1, Variance: 1}
	tests := []struct {
		name   string
		change func(*DamageInput)
		want   int
	}{
		{"武器攻擊力加力量兩倍", func(*DamageInput) {}, 30},
		{"扣除防禦", func(in *DamageInput) { in.Defense = 4 }, 26},
		{"防禦在倍率之後扣除", func(in *DamageInput) { in.Multiplier, in.Defense = 2, 10 }, 50},
		{"全部倍率相乘", func(in *DamageInput) {
			in.Multiplier, in.Affinity, in.Break, in.Critical, in.Variance = 2, 1.25, 1.5, 1.5, 1.05
		}, 177}, // 30 × 5.90625 = 177.1875
		{"四捨五入", func(in *DamageInput) { in.Variance = 1.05 }, 32}, // 31.5
		{"防禦等於傷害時為最低值", func(in *DamageInput) { in.Defense = 30 }, 1},
		{"防禦遠大於傷害", func(in *DamageInput) { in.Defense = 999 }, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := base
			tt.change(&in)
			if got := Damage(in); got != tt.want {
				t.Errorf("Damage(%+v) = %d，預期 %d", in, got, tt.want)
			}
		})
	}
}

func TestLifecycleBoundaries(t *testing.T) {
	b := newBattle(t, fixed(0.5), testFighter("a", "players"), testFighter("m", "monsters"))

	// tick 1 下指令：前搖 3 → tick 4 判定；硬直 2 → tick 6 可行動。
	steps := []struct {
		commands []Command
		want     []EventKind
		phase    Phase
	}{
		{[]Command{attack("a", "m")}, []EventKind{EventActionStarted}, PhaseWindup},
		{[]Command{attack("a", "m")}, []EventKind{EventCommandRejected}, PhaseWindup},
		{nil, nil, PhaseWindup}, // 判定前一個 tick
		{nil, []EventKind{EventHit}, PhaseRecovery},
		{[]Command{attack("a", "m")}, []EventKind{EventCommandRejected}, PhaseRecovery}, // 硬直結束前一個 tick
		{[]Command{attack("a", "m")}, []EventKind{EventReady, EventActionStarted}, PhaseWindup},
	}
	for i, s := range steps {
		events := b.Step(s.commands...)
		tick := Tick(i + 1)
		if got := kinds(events); !slices.Equal(got, s.want) {
			t.Fatalf("tick %d 事件 = %v，預期 %v", tick, got, s.want)
		}
		for _, e := range events {
			if e.Tick != tick {
				t.Errorf("事件 tick = %d，預期 %d", e.Tick, tick)
			}
			if e.Kind == EventCommandRejected && e.Reason != RejectBusy {
				t.Errorf("tick %d 拒絕原因 = %q", tick, e.Reason)
			}
		}
		if got := state(t, b, "a").Phase; got != s.phase {
			t.Fatalf("tick %d 階段 = %q，預期 %q", tick, got, s.phase)
		}
		if tick == 3 && state(t, b, "m").HP != 100 {
			t.Error("判定前就扣血")
		}
	}
	if got := state(t, b, "m").HP; got != 74 {
		t.Errorf("目標 HP = %d，預期 74", got)
	}
	if got := state(t, b, "a").SP; got != 50 {
		t.Errorf("普通攻擊後 SP = %d，預期 50", got)
	}
}

func TestZeroRecovery(t *testing.T) {
	a := testFighter("a", "players")
	a.BasicAttack.Windup, a.BasicAttack.Recovery = 1, 0
	b := newBattle(t, fixed(0.5), a, testFighter("m", "monsters"))

	b.Step(attack("a", "m"))
	if got, want := kinds(b.Step()), []EventKind{EventHit, EventReady}; !slices.Equal(got, want) {
		t.Fatalf("事件 = %v，預期 %v", got, want)
	}
	if got := state(t, b, "a"); got.Phase != PhaseReady || got.PhaseEnd != 0 {
		t.Errorf("狀態 = %+v", got)
	}
}

func TestRejectedCommands(t *testing.T) {
	tests := []struct {
		name    string
		command Command
		want    RejectReason
	}{
		{"行動者不存在", attack("x", "m"), RejectUnknownActor},
		{"未知指令", Command{ActorID: "a", Kind: "dance", TargetID: "m"}, RejectUnknownCommand},
		{"目標不存在", attack("a", "x"), RejectInvalidTarget},
		{"打自己", attack("a", "a"), RejectInvalidTarget},
		{"打隊友", attack("a", "a2"), RejectInvalidTarget},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBattle(t, fixed(0.5), testFighter("a", "players"), testFighter("a2", "players"), testFighter("m", "monsters"))
			events := b.Step(tt.command)
			if len(events) != 1 || events[0].Kind != EventCommandRejected || events[0].Reason != tt.want {
				t.Fatalf("事件 = %+v，預期拒絕原因 %q", events, tt.want)
			}
		})
	}
}

func TestCriticalAndWeakness(t *testing.T) {
	tests := []struct {
		name               string
		rng                fixed
		weak               []content.AttackType
		critical, weakness bool
		damage             int
	}{
		{"一般", 0.5, nil, false, false, 26},
		{"弱點", 0.5, []content.AttackType{content.Slash}, false, true, 34}, // 30×1.25−4 = 33.5
		{"其他屬性弱點", 0.5, []content.AttackType{content.Blunt}, false, false, 26},
		{"暴擊且浮動下限", 0, nil, true, false, 39},               // 30×1.5×0.95−4 = 38.75
		{"暴擊率邊界不暴擊", 0.1, nil, false, false, 25},           // 30×0.96−4 = 24.8
		{"浮動接近上限", fixed(0.999999), nil, false, false, 27}, // 31.5−4 = 27.5 以下
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := testFighter("m", "monsters")
			m.Weaknesses = tt.weak
			b := newBattle(t, tt.rng, testFighter("a", "players"), m)
			b.Step(attack("a", "m"))
			b.Step()
			b.Step()
			events := b.Step()
			want := Event{
				Tick: 4, Kind: EventHit, ActorID: "a", TargetID: "m", Command: CommandBasicAttack,
				Damage: tt.damage, Critical: tt.critical, Weakness: tt.weakness, TargetHP: 100 - tt.damage,
			}
			if len(events) != 1 || events[0] != want {
				t.Errorf("事件 = %+v，預期 %+v", events, want)
			}
		})
	}
}

func TestSameTickKills(t *testing.T) {
	frail := func(id, team string) Fighter {
		f := testFighter(id, team)
		f.MaxHP = 1
		return f
	}

	t.Run("互相擊敗", func(t *testing.T) {
		b := newBattle(t, fixed(0.5), frail("a", "players"), frail("m", "monsters"))
		b.Step(attack("a", "m"), attack("m", "a"))
		b.Step()
		b.Step()
		want := []EventKind{EventHit, EventDefeated, EventHit, EventDefeated, EventBattleEnded}
		if got := kinds(b.Step()); !slices.Equal(got, want) {
			t.Fatalf("事件 = %v，預期 %v", got, want)
		}
		for _, id := range []string{"a", "m"} {
			if got := state(t, b, id); got != (State{SP: 50, Phase: PhaseDefeated}) {
				t.Errorf("%s 狀態 = %+v", id, got)
			}
		}
		events := b.Step(attack("a", "m"))
		if len(events) != 1 || events[0].Reason != RejectDefeated {
			t.Errorf("擊敗後的事件 = %+v", events)
		}
	})

	t.Run("目標已被擊敗則落空但仍有硬直", func(t *testing.T) {
		b := newBattle(t, fixed(0.5), testFighter("a", "players"), testFighter("a2", "players"),
			frail("m", "monsters"), testFighter("m2", "monsters"))
		b.Step(attack("a", "m"), attack("a2", "m"))
		b.Step()
		b.Step()
		want := []EventKind{EventHit, EventDefeated, EventMissed}
		if got := kinds(b.Step()); !slices.Equal(got, want) {
			t.Fatalf("事件 = %v，預期 %v", got, want)
		}
		if got := state(t, b, "a2").Phase; got != PhaseRecovery {
			t.Errorf("階段 = %q", got)
		}
		b.Step()
		events := b.Step(attack("a", "m"))
		if events[len(events)-1].Reason != RejectInvalidTarget {
			t.Errorf("攻擊已擊敗目標的事件 = %+v", events)
		}
	})

	t.Run("前搖中被擊敗則取消", func(t *testing.T) {
		slow := frail("m", "monsters")
		slow.BasicAttack.Windup = 10
		b := newBattle(t, fixed(0.5), testFighter("a", "players"), slow)
		b.Step(attack("a", "m"), attack("m", "a"))
		for range 15 {
			b.Step()
		}
		if got := state(t, b, "a").HP; got != 100 {
			t.Errorf("HP = %d，被擊敗者的攻擊不應命中", got)
		}
	})
}

// fight 讓雙方一有空就攻擊，直到其中一方被擊敗。
func fight(t *testing.T, seed uint64) ([]Event, []State) {
	t.Helper()
	b := newBattle(t, rand.New(rand.NewPCG(seed, 0)), testFighter("a", "players"), testFighter("m", "monsters"))
	var all []Event
	for range 1000 {
		var commands []Command
		for _, pair := range [][2]string{{"a", "m"}, {"m", "a"}} {
			s := state(t, b, pair[0])
			// 硬直在下一個 tick 到期時，指令已可被接受。
			if s.Phase == PhaseReady || (s.Phase == PhaseRecovery && s.PhaseEnd == b.Tick()+1) {
				commands = append(commands, attack(pair[0], pair[1]))
			}
		}
		events := b.Step(commands...)
		all = append(all, events...)
		if slices.Contains(kinds(events), EventDefeated) {
			return all, []State{state(t, b, "a"), state(t, b, "m")}
		}
	}
	t.Fatal("戰鬥沒有結束")
	return nil, nil
}

func TestDeterminism(t *testing.T) {
	events1, states1 := fight(t, 7)
	events2, states2 := fight(t, 7)
	if !reflect.DeepEqual(events1, events2) || !reflect.DeepEqual(states1, states2) {
		t.Error("相同種子與指令序列產生不同結果")
	}
	if slices.ContainsFunc(events1, func(e Event) bool { return e.Kind == EventCommandRejected }) {
		t.Error("出現非預期的拒絕指令")
	}
	other, _ := fight(t, 8)
	if reflect.DeepEqual(events1, other) {
		t.Error("不同種子卻得到相同結果")
	}
}

func TestNewValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Rules, *Fighter)
	}{
		{"暴擊率超過 1", func(r *Rules, _ *Fighter) { r.CriticalChance = 1.1 }},
		{"暴擊率非數字", func(r *Rules, _ *Fighter) { r.CriticalChance = math.NaN() }},
		{"暴擊倍率小於 1", func(r *Rules, _ *Fighter) { r.CriticalMultiplier = 0.5 }},
		{"弱點倍率小於 1", func(r *Rules, _ *Fighter) { r.WeaknessMultiplier = 0 }},
		{"浮動下限為 0", func(r *Rules, _ *Fighter) { r.VarianceMin = 0 }},
		{"浮動下限大於上限", func(r *Rules, _ *Fighter) { r.VarianceMin = 2 }},
		{"缺 ID", func(_ *Rules, f *Fighter) { f.ID = "" }},
		{"ID 重複", func(_ *Rules, f *Fighter) { f.ID = "m" }},
		{"缺隊伍", func(_ *Rules, f *Fighter) { f.Team = "" }},
		{"HP 為 0", func(_ *Rules, f *Fighter) { f.MaxHP = 0 }},
		{"防禦為負", func(_ *Rules, f *Fighter) { f.Defense = -1 }},
		{"倍率為 0", func(_ *Rules, f *Fighter) { f.BasicAttack.Multiplier = 0 }},
		{"前搖為 0", func(_ *Rules, f *Fighter) { f.BasicAttack.Windup = 0 }},
		{"硬直為負", func(_ *Rules, f *Fighter) { f.BasicAttack.Recovery = -1 }},
		{"帶入的 HP 為 0", func(_ *Rules, f *Fighter) { f.Carry = &Vitals{HP: 0, SP: 1} }},
		{"帶入的 HP 超過上限", func(_ *Rules, f *Fighter) { f.Carry = &Vitals{HP: f.MaxHP + 1} }},
		{"帶入的 SP 超過上限", func(_ *Rules, f *Fighter) { f.Carry = &Vitals{HP: 1, SP: f.MaxSP + 1} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, f := testRules(), testFighter("a", "players")
			tt.change(&r, &f)
			if _, err := New(r, []Fighter{testFighter("m", "monsters"), f}, fixed(0.5)); err == nil {
				t.Error("預期回傳錯誤")
			}
		})
	}
	if _, err := New(testRules(), nil, nil); err == nil {
		t.Error("未提供亂數來源應回傳錯誤")
	}
	b := newBattle(t, fixed(0.5), testFighter("a", "players"))
	if _, ok := b.State("x"); ok {
		t.Error("不存在的參戰者應回傳 false")
	}
}

func TestCarryStartsWithGivenVitals(t *testing.T) {
	f := testFighter("a", "players")
	f.MaxSP = 50
	f.Carry = &Vitals{HP: 7, SP: 0}
	b := newBattle(t, fixed(0.5), testFighter("m", "monsters"), f)
	if got := state(t, b, "a"); got.HP != 7 || got.SP != 0 || got.Phase != PhaseReady {
		t.Errorf("帶入的狀態 = %+v", got)
	}
	if got := state(t, b, "m"); got.HP != testFighter("m", "monsters").MaxHP {
		t.Errorf("沒有帶入的參戰者 HP = %d，want 全滿", got.HP)
	}
}
