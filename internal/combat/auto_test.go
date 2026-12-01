package combat

import (
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func autoRules() Rules {
	r := testRules()
	r.Auto = AutoRules{
		SPReserve: 15, AgilityChance: 0.005, ReactionCap: 0.75,
		DefendParryBonus: 0.15, DefendDodgeBonus: 0.15, DefendBlockBonus: 0.2, DefenderTargetChance: 0.8,
	}
	return r
}

// hero 是自動戰鬥角色；chance 依序為招架、迴避、格擋的基礎機率。
func hero(id string, mode Mode, chance ...float64) Fighter {
	f := defender(id)
	f.Auto = &Auto{Mode: mode}
	if len(chance) == 3 {
		f.Auto.ParryChance, f.Auto.DodgeChance, f.Auto.BlockChance = chance[0], chance[1], chance[2]
	}
	return f
}

// foe 是只接受測試指令、普通攻擊前搖為 windup 且不可打斷的敵人。
func foe(id string, windup Tick) Fighter {
	f := striker(id, windup)
	f.MaxHP = 1000
	return f
}

func autoBattle(t *testing.T, rng Random, fighters ...Fighter) *Battle {
	t.Helper()
	return newAIBattle(t, autoRules(), rng, fighters...)
}

// find 回傳事件中第一個符合種類與行動者的事件。
func find(events []Event, kind EventKind, actor string) (Event, bool) {
	i := slices.IndexFunc(events, func(e Event) bool { return e.Kind == kind && e.ActorID == actor })
	if i < 0 {
		return Event{}, false
	}
	return events[i], true
}

// startedAt 回傳 actor 在各 tick 開始的動作。
func startedAt(events map[Tick][]Event, actor string) map[Tick]CommandKind {
	out := map[Tick]CommandKind{}
	for tick, list := range events {
		if e, ok := find(list, EventActionStarted, actor); ok {
			out[tick] = e.Command
		}
	}
	return out
}

func TestChooseDefense(t *testing.T) {
	tests := []struct {
		name   string
		mode   Mode
		change func(*Fighter)
		attack Attack
		rolls  sequence
		want   CommandKind
		used   int // 取用的亂數個數
	}{
		{"招架成功", ModeAttack, nil, Attack{}, sequence{0.34}, CommandParry, 1},
		{"招架剛好失敗改迴避", ModeAttack, nil, Attack{}, sequence{0.35, 0.24}, CommandDodge, 2},
		{"改格擋", ModeAttack, nil, Attack{}, sequence{0.9, 0.9, 0.49}, CommandBlock, 3},
		{"全部沒中就硬吃", ModeAttack, nil, Attack{}, sequence{0.9, 0.9, 0.9}, "", 3},
		{"招架 SP 不足改判", ModeAttack, func(f *Fighter) { f.MaxSP = 7 }, Attack{}, sequence{0}, CommandBlock, 1},
		{"迴避 SP 剛好", ModeAttack, func(f *Fighter) { f.MaxSP = 15 }, Attack{}, sequence{0.9, 0}, CommandDodge, 2},
		{"沒有 SP 無法格擋", ModeAttack, func(f *Fighter) { f.MaxSP = 0 }, Attack{}, nil, "", 0},
		{"不可招架", ModeAttack, nil, Attack{Unparryable: true}, sequence{0}, CommandDodge, 1},
		{"不可格擋", ModeAttack, nil, Attack{Unblockable: true}, sequence{0.9, 0.9}, "", 2},
		{"不能用防禦動作", ModeAttack, func(f *Fighter) { f.Defenses = Defenses{} }, Attack{}, nil, "", 0},
		{"敏捷提高招架", ModeAttack, func(f *Fighter) { f.Auto.Agility = 20 }, Attack{}, sequence{0.44}, CommandParry, 1},
		{"敏捷提高迴避", ModeAttack, func(f *Fighter) { f.Auto.Agility = 20 }, Attack{}, sequence{0.9, 0.34}, CommandDodge, 2},
		{"敏捷不影響格擋", ModeAttack, func(f *Fighter) { f.Auto.Agility = 20 }, Attack{}, sequence{0.9, 0.9, 0.5}, "", 3},
		{"防禦模式招架加成", ModeDefend, nil, Attack{}, sequence{0.49}, CommandParry, 1},
		{"防禦模式迴避加成", ModeDefend, nil, Attack{}, sequence{0.9, 0.39}, CommandDodge, 2},
		{"防禦模式格擋加成", ModeDefend, nil, Attack{}, sequence{0.9, 0.9, 0.69}, CommandBlock, 3},
		{"招架上限", ModeDefend, func(f *Fighter) { f.Auto.Agility = 200 }, Attack{}, sequence{0.75, 0.74}, CommandDodge, 2},
		{"基礎機率為 0 不受加成", ModeDefend, func(f *Fighter) { f.Auto = &Auto{Mode: ModeDefend, Agility: 100} }, Attack{}, nil, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := hero("a", tt.mode, 0.35, 0.25, 0.5)
			if tt.change != nil {
				tt.change(&f)
			}
			// 防禦模式需要同隊有人使用自動戰鬥。
			rolls := slices.Clone(tt.rolls)
			b := autoBattle(t, &rolls, f, hero("b", ModeAttack), foe("m", 10))
			kind, _, ok := b.chooseDefense(b.byID["a"], tt.attack)
			if kind != tt.want || ok != (tt.want != "") {
				t.Errorf("防禦 = %q %v，want %q", kind, ok, tt.want)
			}
			if used := len(tt.rolls) - len(rolls); used != tt.used {
				t.Errorf("取用亂數 %d 個，want %d", used, tt.used)
			}
		})
	}
}

// 敵人在 tick 1 出招、tick 11 判定，防禦恰好在判定前一個 tick 下指令。
func TestDefenseIssuedToCoverImpact(t *testing.T) {
	tests := []struct {
		name   string
		chance []float64
		kind   CommandKind
		want   EventKind
	}{
		{"招架", []float64{1, 0, 0}, CommandParry, EventParried},
		{"迴避", []float64{0, 1, 0}, CommandDodge, EventDodged},
		{"格擋", []float64{0, 0, 1}, CommandBlock, EventHit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := autoBattle(t, fixed(0.5), hero("a", ModeAttack, tt.chance...), foe("m", 10))
			events := run(b, 11, map[Tick][]Command{1: {attack("m", "a")}})
			// 決定防禦後到下指令前不出招。
			if got := startedAt(events, "a"); !reflect.DeepEqual(got, map[Tick]CommandKind{10: tt.kind}) {
				t.Errorf("角色動作 = %v，want tick 10 %s", got, tt.kind)
			}
			e, ok := find(events[11], tt.want, "m")
			if !ok || (tt.kind == CommandBlock && !e.Blocked) {
				t.Errorf("tick 11 事件 = %+v", events[11])
			}
		})
	}
}

// 角色在 tick 1 出手，硬直到期的 tick 決定來不來得及防禦。
func TestDefenseWhileBusy(t *testing.T) {
	tests := []struct {
		name  string
		ready Tick // 角色恢復可行動的 tick
		want  EventKind
	}{
		{"剛好趕上", 11, EventDodged},
		{"晚一個 tick", 12, EventHit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := hero("a", ModeAttack, 0, 1, 0)
			a.BasicAttack.Windup, a.BasicAttack.Recovery = 3, tt.ready-4
			b := autoBattle(t, fixed(0.5), a, foe("m", 10))
			// 敵人在 tick 2 出招，角色此時已在前搖中。
			events := run(b, 12, map[Tick][]Command{2: {attack("m", "a")}})
			if _, ok := find(events[12], tt.want, "m"); !ok {
				t.Errorf("tick 12 事件 = %+v，want %s", events[12], tt.want)
			}
		})
	}
}

func TestBlockReleasedAfterAttack(t *testing.T) {
	m := foe("m", 5)
	m.BasicAttack.Hits, m.BasicAttack.HitInterval = 2, 3
	b := autoBattle(t, fixed(0.5), hero("a", ModeAttack, 0, 0, 1), m)
	events := run(b, 10, map[Tick][]Command{1: {attack("m", "a")}})
	for _, tick := range []Tick{6, 9} {
		if e, ok := find(events[tick], EventHit, "m"); !ok || !e.Blocked {
			t.Errorf("tick %d 事件 = %+v，want 格擋", tick, events[tick])
		}
	}
	if _, ok := find(events[10], EventGuardReleased, "a"); !ok {
		t.Errorf("tick 10 事件 = %+v，want 解除格擋", events[10])
	}
}

// 架勢中又決定格擋另一次攻擊時，等兩次都結束才解除。
func TestBlockHeldForSecondAttack(t *testing.T) {
	b := autoBattle(t, fixed(0.5), hero("a", ModeAttack, 0, 0, 1), foe("m", 5), foe("n", 5))
	events := run(b, 9, map[Tick][]Command{1: {attack("m", "a")}, 3: {attack("n", "a")}})
	if e, ok := find(events[8], EventHit, "n"); !ok || !e.Blocked {
		t.Errorf("tick 8 事件 = %+v，want 格擋", events[8])
	}
	for tick := Tick(1); tick < 9; tick++ {
		if _, ok := find(events[tick], EventGuardReleased, "a"); ok {
			t.Errorf("tick %d 不應解除格擋", tick)
		}
	}
	if _, ok := find(events[9], EventGuardReleased, "a"); !ok {
		t.Errorf("tick 9 事件 = %+v，want 解除格擋", events[9])
	}
}

func TestDefenseDroppedWhenAttackCancelled(t *testing.T) {
	m := foe("m", 10)
	m.BasicAttack.Interruptible = true
	b := autoBattle(t, fixed(0.5), hero("a", ModeDefend, 0, 1, 0), hero("c", ModeAttack), m)
	events := run(b, 10, map[Tick][]Command{1: {attack("m", "a")}})
	if _, ok := find(events[4], EventInterrupted, "m"); !ok {
		t.Fatalf("tick 4 事件 = %+v，want 打斷", events[4])
	}
	if got := startedAt(events, "a"); len(got) != 0 {
		t.Errorf("角色動作 = %v，攻擊取消後不應防禦", got)
	}
}

// 決定後 SP 被耗掉就硬吃，不送出會被拒絕的指令。
func TestDefenseSkippedWithoutSP(t *testing.T) {
	for _, kind := range []CommandKind{CommandDodge, CommandParry, CommandBlock} {
		chance := map[CommandKind][]float64{CommandParry: {1, 0, 0}, CommandDodge: {0, 1, 0}, CommandBlock: {0, 0, 1}}[kind]
		b := autoBattle(t, fixed(0.5), hero("a", ModeAttack, chance...), foe("m", 5))
		run(b, 1, map[Tick][]Command{1: {attack("m", "a")}})
		b.byID["a"].SP = -10
		events := run(b, 5, nil)
		for tick, list := range events {
			if _, ok := find(list, EventCommandRejected, "a"); ok {
				t.Errorf("%s：tick %d 出現拒絕事件", kind, tick)
			}
		}
		if got := startedAt(events, "a"); len(got) != 0 {
			t.Errorf("%s：角色動作 = %v", kind, got)
		}
	}
}

func TestAreaAttackEveryoneReacts(t *testing.T) {
	m := foe("m", 5)
	m.BasicAttack.Area = true
	b := autoBattle(t, fixed(0.5), hero("a", ModeAttack, 0, 1, 0), hero("c", ModeAttack, 0, 1, 0), m)
	events := run(b, 6, map[Tick][]Command{1: {attack("m", "")}})
	for _, id := range []string{"a", "c"} {
		if got := startedAt(events, id)[5]; got != CommandDodge {
			t.Errorf("%s tick 5 = %q，want 迴避", id, got)
		}
	}
}

// choose 讓角色在第一個 tick 做選擇。
func choose(t *testing.T, a Fighter, setup func(*Battle), enemies ...Fighter) (Command, bool) {
	t.Helper()
	b := autoBattle(t, fixed(0.5), append([]Fighter{a}, enemies...)...)
	b.tick = 1
	if setup != nil {
		setup(b)
	}
	return b.command(b.byID["a"])
}

func skill(id string, multiplier float64, hits, cost int, windup Tick) Skill {
	return Skill{ID: id, SPCost: cost, Cooldown: 50, Attack: Attack{
		Type: content.Slash, Multiplier: multiplier, Hits: hits, HitInterval: 1, Windup: windup, Recovery: 2,
	}}
}

func TestChooseSkill(t *testing.T) {
	a := hero("a", ModeAttack)
	// total：big 3.0（單段）、multi 3.2（兩段）、small 1.5。SP 上限 50。
	a.Skills = []Skill{skill("big", 3, 1, 40, 8), skill("multi", 1.6, 2, 30, 8), skill("small", 1.5, 1, 10, 8)}
	broken := func(b *Battle) { b.byID["m"].Phase = PhaseBroken }
	tests := []struct {
		name  string
		setup func(*Battle)
		want  string // 空字串表示普通攻擊
	}{
		{"總倍率最高且保留 SP", nil, "multi"},
		{"保留量剛好", func(b *Battle) { b.byID["a"].SP = 45 }, "multi"},
		{"保留量少一點", func(b *Battle) { b.byID["a"].SP = 44 }, "small"},
		{"冷卻中", func(b *Battle) { b.byID["a"].readyAt["multi"] = 2 }, "small"},
		{"冷卻剛好結束", func(b *Battle) { b.byID["a"].readyAt["multi"] = 1 }, "multi"},
		{"都不能用時普通攻擊", func(b *Battle) { b.byID["a"].SP = 24 }, ""},
		{"破綻中不保留", func(b *Battle) { broken(b); b.byID["a"].SP = 30 }, "multi"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, ok := choose(t, a, tt.setup, foe("m", 10))
			if !ok || c.SkillID != tt.want || c.TargetID != "m" || (tt.want == "") != (c.Kind == CommandBasicAttack) {
				t.Errorf("指令 = %+v %v，want 劍技 %q", c, ok, tt.want)
			}
		})
	}
}

func TestTargetPriority(t *testing.T) {
	enemies := []Fighter{foe("m", 10), foe("n", 10), foe("o", 10)}
	enemies[2].MaxHP = 100
	tests := []struct {
		name  string
		setup func(*Battle)
		want  string
	}{
		{"同比例依進場順序", nil, "m"},
		{"HP 比例最低", func(b *Battle) { b.byID["n"].HP = 500; b.byID["o"].HP = 40 }, "o"},
		{"破綻優先", func(b *Battle) { b.byID["o"].HP = 1; b.byID["n"].Phase = PhaseBroken }, "n"},
		{"多個破綻比 HP", func(b *Battle) {
			b.byID["m"].Phase, b.byID["n"].Phase = PhaseBroken, PhaseBroken
			b.byID["n"].HP = 10
		}, "n"},
		{"跳過已倒下", func(b *Battle) { b.byID["m"].Phase = PhaseDefeated }, "n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, ok := choose(t, hero("a", ModeAttack), tt.setup, enemies...)
			if !ok || c.TargetID != tt.want {
				t.Errorf("目標 = %q %v，want %q", c.TargetID, ok, tt.want)
			}
		})
	}
}

func TestChooseInterrupt(t *testing.T) {
	a := hero("a", ModeAttack) // 普通攻擊前搖 3
	a.Skills = []Skill{skill("quick", 1, 1, 50, 2), skill("slow", 3, 1, 10, 6)}
	m, n := foe("m", 10), foe("n", 10)
	m.BasicAttack.Interruptible = true
	n.BasicAttack.Interruptible = true
	// winding 讓 id 進入前搖，在 impact 判定。
	winding := func(b *Battle, id string, impact Tick) {
		f := b.byID[id]
		f.Phase, f.PhaseEnd, f.action = PhaseWindup, impact, action{kind: CommandBasicAttack, attack: f.BasicAttack}
	}
	tests := []struct {
		name   string
		setup  func(*Battle)
		skill  string
		target string
	}{
		{"用前搖最短者且不保留 SP", func(b *Battle) { winding(b, "n", 8) }, "quick", "n"},
		{"剛好趕得上", func(b *Battle) { winding(b, "n", 4) }, "quick", "n"},
		{"同一 tick 判定打斷不了", func(b *Battle) { winding(b, "n", 3) }, "slow", "m"},
		{"沒 SP 用普通攻擊打斷", func(b *Battle) { b.byID["a"].SP = 9; winding(b, "n", 5) }, "", "n"},
		{"只挑趕得上的目標", func(b *Battle) { winding(b, "m", 2); winding(b, "n", 9); b.byID["m"].HP = 1 }, "quick", "n"},
		{"不可打斷", func(b *Battle) { winding(b, "n", 8); b.byID["n"].action.attack.Interruptible = false }, "slow", "m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, ok := choose(t, a, tt.setup, m, n)
			if !ok || c.SkillID != tt.skill || c.TargetID != tt.target {
				t.Errorf("指令 = %+v %v，want %q → %q", c, ok, tt.skill, tt.target)
			}
		})
	}
}

func TestNoCommand(t *testing.T) {
	skillsOnly := hero("a", ModeAttack)
	skillsOnly.BasicAttack = Attack{}
	tests := []struct {
		name  string
		a     Fighter
		setup func(*Battle)
	}{
		{"沒有敵人", hero("a", ModeAttack), func(b *Battle) { b.byID["m"].Phase = PhaseDefeated }},
		{"已倒下", hero("a", ModeAttack), func(b *Battle) { b.byID["a"].Phase = PhaseDefeated }},
		{"硬直中", hero("a", ModeAttack), func(b *Battle) { b.byID["a"].Phase = PhaseRecovery }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if c, ok := choose(t, tt.a, tt.setup, foe("m", 10)); ok {
				t.Errorf("不應下指令：%+v", c)
			}
		})
	}
	b := autoBattle(t, fixed(0.5), hero("a", ModeDefend), hero("c", ModeAttack), foe("m", 10))
	if c, ok := b.command(b.byID["a"]); ok {
		t.Errorf("自動防禦不應攻擊：%+v", c)
	}
}

func TestMonsterAimsAtDefenders(t *testing.T) {
	tests := []struct {
		name  string
		rolls sequence // 選招、是否打防禦者
		want  string
	}{
		{"打防禦者", sequence{0, 0.79}, "d"},
		{"打其他人", sequence{0, 0.8}, "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rolls := slices.Clone(tt.rolls)
			b := autoBattle(t, &rolls, hero("a", ModeAttack), hero("d", ModeDefend), monster(move("bite", 0)))
			// 仇恨不影響先分群的結果。
			b.byID["m"].threat["a"] = 100
			e, ok := started(b.Step(), "m")
			if !ok || e.TargetID != tt.want {
				t.Errorf("目標 = %q，want %q", e.TargetID, tt.want)
			}
		})
	}
}

func TestDefenderHatredPicksOne(t *testing.T) {
	b := autoBattle(t, &sequence{0, 0}, hero("a", ModeAttack), hero("d", ModeDefend), hero("e", ModeDefend), monster(move("bite", 0)))
	b.byID["m"].threat["e"] = 1
	if e, _ := started(b.Step(), "m"); e.TargetID != "e" {
		t.Errorf("目標 = %q，want e", e.TargetID)
	}
}

func TestModeSwitchWhenOnlyDefendersRemain(t *testing.T) {
	a := hero("a", ModeAttack)
	a.MaxHP = 1
	b := autoBattle(t, fixed(0.5), a, hero("d", ModeDefend), hero("e", ModeDefend), foe("m", 3))
	events := run(b, 5, map[Tick][]Command{1: {attack("m", "a")}})
	for _, id := range []string{"d", "e"} {
		got, ok := find(events[4], EventModeChanged, id)
		if !ok || got.Mode != ModeAttack || b.Mode(id) != ModeAttack {
			t.Errorf("%s：事件 = %+v、模式 = %q", id, got, b.Mode(id))
		}
		if startedAt(events, id)[5] != CommandBasicAttack {
			t.Errorf("%s 切換後應開始攻擊", id)
		}
	}
	if _, ok := find(events[5], EventModeChanged, "d"); ok {
		t.Error("模式只切換一次")
	}
	if b.Mode("m") != "" || b.Mode("nobody") != "" {
		t.Error("非自動戰鬥角色沒有模式")
	}
}

func TestAutoValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Rules, *Fighter)
	}{
		{"全隊防禦", func(_ *Rules, f *Fighter) { f.Auto.Mode = ModeDefend }},
		{"未知模式", func(_ *Rules, f *Fighter) { f.Auto.Mode = "run" }},
		{"敏捷為負", func(_ *Rules, f *Fighter) { f.Auto.Agility = -1 }},
		{"機率超過一", func(_ *Rules, f *Fighter) { f.Auto.DodgeChance = 1.1 }},
		{"與怪物招式並用", func(_ *Rules, f *Fighter) {
			f.Skills = []Skill{move("bite", 0)}
			f.Moves = []Move{{SkillID: "bite", Weight: 1}}
		}},
		{"保留 SP 為負", func(r *Rules, _ *Fighter) { r.Auto.SPReserve = -1 }},
		{"規則機率超過一", func(r *Rules, _ *Fighter) { r.Auto.ReactionCap = 2 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules, f := autoRules(), hero("a", ModeAttack)
			tt.change(&rules, &f)
			if _, err := New(rules, []Fighter{f}, fixed(0.5)); err == nil {
				t.Error("New 應回傳錯誤")
			}
		})
	}
}

// 用專案內容讓三種武器各自對上兩隻灰脊狼，不送任何指令打到分出勝負。
func autoFight(t *testing.T, c *content.Content, weapon string, seed uint64) []Event {
	t.Helper()
	rules := autoRules()
	rules.SPRegenIdle, rules.SPRegenBusy = c.Rules.SPRegenIdle, c.Rules.SPRegenBusy
	rules.BreakDuration = Tick(c.Rules.BreakDuration)
	rules.AIStaleTicks, rules.ParryThreat = Tick(c.Rules.AIStaleTicks), c.Rules.ParryThreat
	rules.Auto = AutoRulesFromContent(c.Rules)
	rules.SwitchMultiplier, rules.SwitchSP = c.Rules.Switch.DamageMultiplier, c.Rules.Switch.SPRestore

	base := Fighter{ID: "a", Team: "players", MaxHP: 300, MaxSP: 100, Attack: 20, Strength: 5, Defense: 5}
	a, err := CharacterFromContent(base, c.Weapons[weapon], c.Skills, c.Rules, ModeAttack, 10)
	if err != nil {
		t.Fatal(err)
	}
	fighters := []Fighter{a}
	for _, id := range []string{"w1", "w2"} {
		w, err := MonsterFromContent(c.Monsters["gray_wolf"], c.Skills, id, "monsters")
		if err != nil {
			t.Fatal(err)
		}
		fighters = append(fighters, w)
	}
	b := newAIBattle(t, rules, rand.New(rand.NewPCG(seed, 1)), fighters...)

	var events []Event
	for b.Tick() < 6000 {
		events = append(events, b.Step()...)
		alive := map[string]bool{}
		for _, f := range b.order {
			if f.Phase != PhaseDefeated {
				alive[f.Team] = true
			}
		}
		if len(alive) < 2 {
			return events
		}
	}
	t.Fatalf("%s 種子 %d：6000 tick 內沒有分出勝負", weapon, seed)
	return nil
}

func TestProjectAutoBattle(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	for weapon := range c.Weapons {
		for seed := range uint64(20) {
			events := autoFight(t, c, weapon, seed)
			// 自動下的指令都應該被接受。
			for _, e := range events {
				if e.Kind == EventCommandRejected {
					t.Fatalf("%s 種子 %d：指令被拒絕 %+v", weapon, seed, e)
				}
			}
			if !reflect.DeepEqual(events, autoFight(t, c, weapon, seed)) {
				t.Fatalf("%s 種子 %d：相同亂數結果不同", weapon, seed)
			}
		}
	}
	w := c.Weapons["rapier"]
	w.SkillIDs = []string{"missing"}
	if _, err := CharacterFromContent(Fighter{}, w, c.Skills, c.Rules, ModeAttack, 0); err == nil {
		t.Error("招式不存在應回傳錯誤")
	}
}
