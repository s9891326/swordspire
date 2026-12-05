package combat

import (
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// sequence 依序回傳指定的亂數，用完後回傳 0.5。
type sequence []float64

func (s *sequence) Float64() float64 {
	if len(*s) == 0 {
		return 0.5
	}
	v := (*s)[0]
	*s = (*s)[1:]
	return v
}

func move(id string, cooldown Tick) Skill {
	return Skill{ID: id, Cooldown: cooldown, Telegraph: id + " 預兆", Attack: Attack{Type: content.Slash, Multiplier: 1, Windup: 3, Recovery: 2}}
}

// monster 是只用招式的 AI 怪物，每招權重相同。
func monster(skills ...Skill) Fighter {
	f := testFighter("m", "monsters")
	f.MaxHP, f.BasicAttack, f.Skills = 1000, Attack{}, skills
	for _, s := range skills {
		f.Moves = append(f.Moves, Move{SkillID: s.ID, Weight: 1})
	}
	return f
}

// started 回傳事件中 actor 開始施放的動作。
func started(events []Event, actor string) (Event, bool) {
	i := slices.IndexFunc(events, func(e Event) bool { return e.Kind == EventActionStarted && e.ActorID == actor })
	if i < 0 {
		return Event{}, false
	}
	return events[i], true
}

func newAIBattle(t *testing.T, rules Rules, rng Random, fighters ...Fighter) *Battle {
	t.Helper()
	b, err := New(rules, fighters, rng)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMonsterTelegraphsAttack(t *testing.T) {
	b := newBattle(t, fixed(0.5), testFighter("a", "players"), monster(move("claw", 0)))
	e, ok := started(b.Step(), "m")
	want := Event{
		Tick: 1, Kind: EventActionStarted, ActorID: "m", TargetID: "a", Command: CommandSkill, SkillID: "claw",
		ImpactTick: 4, Telegraph: "claw 預兆",
	}
	if !ok || e != want {
		t.Fatalf("事件 = %+v，預期 %+v", e, want)
	}
	// tick 4 判定、硬直 2 → tick 6 可行動並立即出下一招。
	events := run(b, 6, nil)
	if got := kinds(events[4]); !slices.Equal(got, []EventKind{EventHit}) {
		t.Fatalf("tick 4 事件 = %v", got)
	}
	if got := kinds(events[6]); !slices.Equal(got, []EventKind{EventReady, EventActionStarted}) {
		t.Fatalf("tick 6 事件 = %v", got)
	}
}

func TestMonsterSkipsUnusableMoves(t *testing.T) {
	costly := move("costly", 0)
	costly.SPCost = 99
	// claw 冷卻 20：tick 1 施放，tick 21 才能再用。
	b := newBattle(t, fixed(0), testFighter("a", "players"), monster(costly, move("claw", 20)))
	var ticks []Tick
	for b.Tick() < 21 {
		for _, e := range b.Step() {
			if e.Kind == EventCommandRejected {
				t.Fatalf("AI 不應送出被拒絕的指令：%+v", e)
			}
			if e.Kind == EventActionStarted {
				if e.SkillID != "claw" {
					t.Fatalf("選到 %q", e.SkillID)
				}
				ticks = append(ticks, e.Tick)
			}
		}
	}
	if !slices.Equal(ticks, []Tick{1, 21}) {
		t.Errorf("施放於 %v，預期 [1 21]", ticks)
	}
}

func TestMonsterMoveWeights(t *testing.T) {
	tests := []struct {
		name    string
		weights [2]int
		roll    float64
		want    string
	}{
		// 兩招都沒用過，閒置倍率相同，比例只看權重 3:1。
		{"落在第一招尾端", [2]int{3, 1}, 0.7499, "x"},
		{"落在第二招開頭", [2]int{3, 1}, 0.75, "y"},
		{"最大亂數", [2]int{1, 1}, 0.999999, "y"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := monster(move("x", 0), move("y", 0))
			m.Moves[0].Weight, m.Moves[1].Weight = tt.weights[0], tt.weights[1]
			b := newBattle(t, &sequence{tt.roll}, testFighter("a", "players"), m)
			if e, _ := started(b.Step(), "m"); e.SkillID != tt.want {
				t.Errorf("選到 %q，預期 %q", e.SkillID, tt.want)
			}
		})
	}
}

// 剛用過的招式倍率較低：第二次選招時 x 閒置 5 tick（1.5）、y 從未用過（2），分界為 3/7。
func TestMonsterPrefersIdleMoves(t *testing.T) {
	for _, tt := range []struct {
		roll float64
		want string
	}{{0.42, "x"}, {0.44, "y"}} {
		rules := testRules()
		rules.AIStaleTicks = 10
		// 第一次選 x；命中取兩個亂數；第二次選招。
		rng := &sequence{0, 0.5, 0.5, tt.roll}
		b := newAIBattle(t, rules, rng, testFighter("a", "players"), monster(move("x", 0), move("y", 0)))
		events := run(b, 6, nil)
		if e, _ := started(events[6], "m"); e.SkillID != tt.want {
			t.Errorf("亂數 %v 選到 %q，預期 %q", tt.roll, e.SkillID, tt.want)
		}
	}
}

func TestMonsterTargetsHighestThreat(t *testing.T) {
	fast := testFighter("b", "players")
	fast.BasicAttack.Windup = 1
	// 開場同分時依亂數選目標：0 選第一人。
	b := newBattle(t, &sequence{0, 0}, testFighter("a", "players"), fast, monster(move("claw", 0)))
	events := run(b, 6, map[Tick][]Command{1: {attack("b", "m")}})
	if e, _ := started(events[1], "m"); e.TargetID != "a" {
		t.Fatalf("第一次目標 = %q", e.TargetID)
	}
	if got := b.Threat("m", "b"); got != 26 {
		t.Fatalf("傷害仇恨 = %d，預期 26", got)
	}
	if e, _ := started(events[6], "m"); e.TargetID != "b" {
		t.Errorf("第二次目標 = %q，預期仇恨較高的 b", e.TargetID)
	}
}

func TestMonsterTieBreaksRandomly(t *testing.T) {
	b := newBattle(t, &sequence{0, 0.99}, testFighter("a", "players"), testFighter("b", "players"), monster(move("claw", 0)))
	if e, _ := started(b.Step(), "m"); e.TargetID != "b" {
		t.Errorf("目標 = %q，預期 b", e.TargetID)
	}
}

func TestThreatFromParryAndOverkill(t *testing.T) {
	rules := testRules()
	rules.ParryThreat = 50
	m := monster(move("claw", 0))
	m.MaxHP = 10
	a := defender("a")
	a.BasicAttack.Windup = 10
	b := newAIBattle(t, rules, fixed(0.5), a, m)
	// 怪物 tick 4 判定，招架窗口 tick 3～6。
	run(b, 4, map[Tick][]Command{2: {defend("a", CommandParry)}})
	if got := b.Threat("m", "a"); got != 50 {
		t.Fatalf("招架仇恨 = %d，預期 50", got)
	}
	run(b, 25, map[Tick][]Command{12: {attack("a", "m")}})
	// 超出剩餘 HP 的傷害不計。
	if got := b.Threat("m", "a"); got != 60 {
		t.Errorf("仇恨 = %d，預期 60", got)
	}
	if b.Threat("a", "m") != 0 || b.Threat("nobody", "a") != 0 {
		t.Error("非怪物或不存在者的仇恨應為 0")
	}
}

func TestMonsterStopsWithoutEnemies(t *testing.T) {
	weak := testFighter("a", "players")
	weak.MaxHP = 1
	area := move("sweep", 0)
	area.Attack.Area = true
	b := newBattle(t, fixed(0.5), weak, monster(area))
	run(b, 4, nil)
	for range 10 {
		if _, ok := started(b.Step(), "m"); ok {
			t.Fatal("沒有敵人時不應出招")
		}
	}
	got := b.Step(Command{ActorID: "m", Kind: CommandSkill, SkillID: "sweep"})
	if len(got) != 1 || got[0].Reason != RejectInvalidTarget {
		t.Errorf("事件 = %+v", got)
	}
}

func TestBasicAttackUnavailable(t *testing.T) {
	b := newBattle(t, fixed(0.5), testFighter("a", "players"), monster(move("claw", 100)))
	run(b, 10, nil)
	got := b.Step(attack("m", "a"))
	if len(got) != 1 || got[0].Reason != RejectUnavailable {
		t.Errorf("事件 = %+v", got)
	}
}

func TestUnparryableAndUnblockable(t *testing.T) {
	tests := []struct {
		name    string
		kind    CommandKind
		change  func(*Attack)
		want    EventKind
		blocked bool
		hp      int
	}{
		{"不可招架照常命中", CommandParry, func(a *Attack) { a.Unparryable = true }, EventHit, false, 74},
		{"不可招架仍可迴避", CommandDodge, func(a *Attack) { a.Unparryable = true }, EventDodged, false, 100},
		{"不可格擋不減傷", CommandBlock, func(a *Attack) { a.Unblockable = true }, EventHit, false, 74},
		{"可格擋有減傷", CommandBlock, func(*Attack) {}, EventHit, true, 92},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := striker("m", 3)
			tt.change(&m.BasicAttack)
			b := newBattle(t, fixed(0.5), defender("a"), m)
			events := run(b, 4, map[Tick][]Command{1: {attack("m", "a")}, 2: {defend("a", tt.kind)}})
			got := events[4]
			if len(got) == 0 || got[0].Kind != tt.want || got[0].Blocked != tt.blocked {
				t.Fatalf("事件 = %+v", got)
			}
			if hp := state(t, b, "a").HP; hp != tt.hp {
				t.Errorf("HP = %d，預期 %d", hp, tt.hp)
			}
			if st := state(t, b, "m"); st.Phase == PhaseBroken {
				t.Error("攻擊者不應進入破綻")
			}
		})
	}
}

// 範圍攻擊對每名存活敵人各自結算，任一人招架即取消剩餘段數。
func TestAreaAttack(t *testing.T) {
	m := striker("m", 3)
	m.BasicAttack.Area, m.BasicAttack.Hits, m.BasicAttack.HitInterval = true, 2, 2
	b := newBattle(t, fixed(0.5), defender("parry"), defender("dodge"), defender("block"), defender("open"), m)
	events := run(b, 6, map[Tick][]Command{
		1: {attack("m", "")},
		2: {defend("parry", CommandParry), defend("dodge", CommandDodge), defend("block", CommandBlock)},
	})
	var got []EventKind
	var targets []string
	for _, e := range events[4] {
		if e.ActorID == "m" && e.Kind != EventBroken {
			got, targets = append(got, e.Kind), append(targets, e.TargetID)
		}
	}
	if !slices.Equal(got, []EventKind{EventParried, EventDodged, EventHit, EventHit}) ||
		!slices.Equal(targets, []string{"parry", "dodge", "block", "open"}) {
		t.Fatalf("事件 = %v %v", got, targets)
	}
	for id, hp := range map[string]int{"parry": 100, "dodge": 100, "block": 92, "open": 74} {
		if got := state(t, b, id).HP; got != hp {
			t.Errorf("%s HP = %d，預期 %d", id, got, hp)
		}
	}
	if st := state(t, b, "m"); st.Phase != PhaseBroken {
		t.Errorf("攻擊者狀態 = %+v", st)
	}
	if slices.Contains(kinds(events[6]), EventHit) {
		t.Errorf("第二段應取消：%+v", events[6])
	}
}

func TestAreaMultiHit(t *testing.T) {
	m := striker("m", 3)
	m.BasicAttack.Area, m.BasicAttack.Hits, m.BasicAttack.HitInterval = true, 3, 2
	weak := testFighter("b", "players")
	weak.MaxHP = 1
	b := newBattle(t, fixed(0.5), testFighter("a", "players"), weak, m)
	// 指令帶的目標會被忽略。
	events := run(b, 8, map[Tick][]Command{1: {attack("m", "m")}})
	if e := events[1][0]; e.Kind != EventActionStarted || e.TargetID != "" {
		t.Fatalf("事件 = %+v", e)
	}
	// 第一段兩人命中且 b 倒地，之後只打 a。
	want := map[Tick][]EventKind{
		4: {EventHit, EventHit, EventDefeated},
		6: {EventHit},
		8: {EventHit},
	}
	for tick, kindsWant := range want {
		got := slices.DeleteFunc(kinds(events[tick]), func(k EventKind) bool { return k == EventReady })
		if !slices.Equal(got, kindsWant) {
			t.Errorf("tick %d 事件 = %+v", tick, events[tick])
		}
	}
}

// 判定前敵人全滅時回報一次落空。
func TestAreaMissesWhenNoEnemyLeft(t *testing.T) {
	area := striker("m", 5)
	area.BasicAttack.Area = true
	weak := testFighter("a", "players")
	weak.MaxHP = 1
	b := newBattle(t, fixed(0.5), weak, area, striker("n", 1))
	events := run(b, 6, map[Tick][]Command{1: {attack("m", ""), attack("n", "a")}})
	got := events[6]
	if len(got) == 0 || got[0].Kind != EventMissed || got[0].TargetID != "" {
		t.Errorf("事件 = %+v", got)
	}
}

func TestMoveValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Rules, *Fighter)
	}{
		{"招式不在清單", func(_ *Rules, f *Fighter) { f.Moves[0].SkillID = "none" }},
		{"招式重複", func(_ *Rules, f *Fighter) { f.Moves = append(f.Moves, f.Moves[0]) }},
		{"權重為零", func(_ *Rules, f *Fighter) { f.Moves[0].Weight = 0 }},
		{"填了錯誤的普通攻擊", func(_ *Rules, f *Fighter) { f.BasicAttack.Windup = 1 }},
		{"沒有招式也沒有普通攻擊", func(_ *Rules, f *Fighter) { f.Moves = nil }},
		{"閒置時間為負", func(r *Rules, _ *Fighter) { r.AIStaleTicks = -1 }},
		{"招架仇恨為負", func(r *Rules, _ *Fighter) { r.ParryThreat = -1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, f := testRules(), monster(move("claw", 0))
			tt.change(&r, &f)
			if _, err := New(r, []Fighter{f}, fixed(0.5)); err == nil {
				t.Error("預期回傳錯誤")
			}
		})
	}
}

// 專案附帶的每隻怪物都能自行出招打完整場戰鬥，相同種子結果相同。
func TestProjectMonsters(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	rules := testRules()
	rules.AIStaleTicks, rules.ParryThreat = Tick(c.Rules.AIStaleTicks), c.Rules.ParryThreat
	for id, def := range c.Monsters {
		m, err := MonsterFromContent(def, c.Skills, "m", "monsters")
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if err := SummonsFromContent(&m, def, c); err != nil {
			t.Fatalf("%s: %v", id, err)
		}

		fight := func() []Event {
			battle := newAIBattle(t, rules, rand.New(rand.NewPCG(1, 2)),
				testFighter("a", "players"), testFighter("b", "players"), m)
			var events []Event
			for range 2000 {
				events = append(events, battle.Step()...)
			}
			if m.FleeAfter > 0 { // 稀有怪打不完就逃走
				if !battle.Fled("m") {
					t.Errorf("%s 沒有逃走", id)
				}
			} else if state(t, battle, "a").HP != 0 || state(t, battle, "b").HP != 0 {
				t.Errorf("%s 未打倒不還手的隊伍", id)
			}
			return events
		}
		first := fight()
		used := map[string]bool{}
		for _, e := range first {
			if e.Kind == EventActionStarted {
				if e.Telegraph == "" {
					t.Errorf("%s 出招沒有預兆：%+v", id, e)
				}
				used[e.SkillID] = true
			}
		}
		if len(used) != len(def.Moves) {
			t.Errorf("%s 只用了 %v", id, used)
		}
		if !reflect.DeepEqual(first, fight()) {
			t.Errorf("%s 相同種子結果不同", id)
		}
	}
	missing := content.Monster{Moves: []content.Move{{SkillID: "none"}}}
	if _, err := MonsterFromContent(missing, c.Skills, "m", "monsters"); err == nil {
		t.Error("找不到招式應回傳錯誤")
	}
}
