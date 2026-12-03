package combat

import (
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func statusRules() Rules {
	r := autoRules()
	r.Auto.PotionHPRatio, r.Auto.BleedPotionHPRatio = 0.35, 0.6
	r.Status = content.StatusRules{
		Poison:    content.Dot{Duration: 100, Interval: 10, DamageRatio: 0.2},
		Bleed:     content.Dot{Duration: 25, Interval: 10, DamageRatio: 0.2},
		Paralysis: content.Paralysis{Duration: 60, WindupMultiplier: 1.5},
		Stun:      content.Stun{Duration: 20, Immunity: 60},
	}
	r.Combo = content.ComboRules{Window: 4, WindupMultiplier: 0.6}
	return r
}

// inflicter 的普通攻擊（前搖 3）命中時擲 s，機率 1。
func inflicter(id, team string, s content.Status) Fighter {
	f := testFighter(id, team)
	f.MaxHP = 1000
	f.BasicAttack.Inflict, f.BasicAttack.InflictChance = s, 1
	return f
}

func statusBattle(t *testing.T, fighters ...Fighter) *Battle {
	t.Helper()
	b, err := New(statusRules(), fighters, fixed(0.5))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// until 推進到指定 tick（含），回傳最後一個 tick 的事件。
func until(b *Battle, tick Tick, commands ...Command) []Event {
	var events []Event
	for b.Tick() < tick {
		events = b.Step(commands...)
		commands = nil
	}
	return events
}

// 在 t 生效的持續傷害於 t+間隔起每次結算，t+持續時間到期（先結算傷害）。
func TestDotBoundaries(t *testing.T) {
	tests := []struct {
		status content.Status
		pulses []Tick
		end    Tick
	}{
		{content.StatusPoison, []Tick{14, 24, 34, 44, 54, 64, 74, 84, 94, 104}, 104},
		{content.StatusBleed, []Tick{14, 24}, 29},
	}
	for _, tt := range tests {
		a := testFighter("a", "players")
		a.MaxHP = 1000
		b := statusBattle(t, inflicter("wolf", "monsters", tt.status), a)
		var pulses []Tick
		var ended Tick
		b.Step(attack("wolf", "a"))
		for b.Tick() < 130 {
			events := b.Step()
			if e, ok := find(events, EventStatusApplied, "a"); ok && (e.Tick != 4 || e.Status != tt.status) {
				t.Fatalf("%s 生效 = %+v", tt.status, e)
			}
			if e, ok := find(events, EventStatusDamage, "a"); ok {
				if e.Damage != 6 { // (20 + 5×2) × 0.2
					t.Fatalf("%s 傷害 = %d", tt.status, e.Damage)
				}
				pulses = append(pulses, e.Tick)
			}
			if e, ok := find(events, EventStatusEnded, "a"); ok {
				ended = e.Tick
			}
		}
		if !slices.Equal(pulses, tt.pulses) || ended != tt.end || len(b.Statuses("a")) != 0 {
			t.Errorf("%s：傷害 %v、結束 %d、剩餘 %v", tt.status, pulses, ended, b.Statuses("a"))
		}
	}
}

// 重複施加重新計時，傷害節奏不變。
func TestDotRefresh(t *testing.T) {
	a := testFighter("a", "players")
	a.MaxHP = 1000
	b := statusBattle(t, inflicter("wolf", "monsters", content.StatusPoison), a)
	until(b, 4, attack("wolf", "a"))
	until(b, 9)
	until(b, 13, attack("wolf", "a")) // 再次生效於 tick 13
	if _, ok := find(b.Step(), EventStatusDamage, "a"); !ok {
		t.Fatal("tick 14 應照原節奏結算")
	}
	until(b, 112)
	if len(b.Statuses("a")) != 1 {
		t.Fatal("tick 112 應仍中毒")
	}
	until(b, 113)
	if len(b.Statuses("a")) != 0 {
		t.Fatal("tick 113 應到期")
	}
}

func TestDotKills(t *testing.T) {
	a, wolf := testFighter("a", "players"), inflicter("wolf", "monsters", content.StatusPoison)
	a.LastHit = true
	b := statusBattle(t, wolf, a)
	until(b, 4, attack("wolf", "a"))
	b.byID["a"].HP = 6
	events := until(b, 14)
	if _, ok := find(events, EventDefeated, "a"); !ok || b.Killer("a") != "wolf" {
		t.Fatalf("毒殺 = %+v", events)
	}
	if _, ok := find(events, EventLastHit, "wolf"); !ok {
		t.Fatal("毒殺應算最後一擊")
	}
	if winner, ended := b.Outcome(); !ended || winner != "monsters" || len(b.Statuses("a")) != 0 {
		t.Fatalf("結果 = %q %v %v", winner, ended, b.Statuses("a"))
	}
}

func TestParalysis(t *testing.T) {
	a := defender("a")
	a.MaxHP = 1000
	b := statusBattle(t, inflicter("wolf", "monsters", content.StatusParalysis), a)
	until(b, 4, attack("wolf", "a")) // 生效於 tick 4，持續到 tick 64
	e := b.Step(Command{ActorID: "a", Kind: CommandParry})[0]
	if e.Reason != RejectUnavailable {
		t.Fatalf("麻痺中招架 = %+v", e)
	}
	e, _ = find(b.Step(attack("a", "wolf")), EventActionStarted, "a") // tick 6，前搖 3 → 4.5 四捨五入 5
	if e.ImpactTick != 11 {
		t.Fatalf("麻痺前搖 = %+v", e)
	}
	until(b, 63)
	if len(b.Statuses("a")) != 1 {
		t.Fatal("tick 63 應仍麻痺")
	}
	until(b, 64)
	if len(b.Statuses("a")) != 0 {
		t.Fatal("tick 64 應解除")
	}
}

func TestStunExpiresAndImmunity(t *testing.T) {
	a := testFighter("a", "players")
	a.MaxHP = 1000
	a.BasicAttack.Windup = 30
	b := statusBattle(t, inflicter("wolf", "monsters", content.StatusStun), a)
	events := until(b, 4, attack("wolf", "a"), attack("a", "wolf"))
	if _, ok := find(events, EventStatusApplied, "a"); !ok || state(t, b, "a").Phase != PhaseStunned || state(t, b, "a").PhaseEnd != 24 {
		t.Fatalf("暈眩 = %+v %+v", events, state(t, b, "a"))
	}
	if e := b.Step(attack("a", "wolf"))[0]; e.Reason != RejectBusy {
		t.Fatalf("暈眩中出招 = %+v", e)
	}
	until(b, 23)
	if state(t, b, "a").Phase != PhaseStunned {
		t.Fatal("tick 23 應仍暈眩")
	}
	events = until(b, 24)
	if e, ok := find(events, EventStatusEnded, "a"); !ok || e.Cause != CauseExpired || state(t, b, "a").Phase != PhaseReady {
		t.Fatalf("到期 = %+v", events)
	}
	// 免疫到 tick 84：判定在 83 不生效，在 84 生效。
	until(b, 79)
	if events = until(b, 83, attack("wolf", "a")); len(b.Statuses("a")) != 0 {
		t.Fatalf("免疫中 = %+v", events)
	}
	until(b, 86)
	if until(b, 90, attack("wolf", "a")); len(b.Statuses("a")) != 1 {
		t.Fatal("免疫結束後應可暈眩")
	}
}

func TestStunWokenByHit(t *testing.T) {
	a := testFighter("a", "players")
	a.MaxHP = 1000
	b := statusBattle(t, inflicter("wolf", "monsters", content.StatusStun), a)
	until(b, 4, attack("wolf", "a"))
	until(b, 6)
	events := until(b, 10, attack("wolf", "a")) // tick 7 下指令、10 判定
	if e, ok := find(events, EventStatusEnded, "a"); !ok || e.Cause != CauseWoken {
		t.Fatalf("清醒 = %+v", events)
	}
	if state(t, b, "a").Phase != PhaseReady || len(b.Statuses("a")) != 0 {
		t.Fatalf("狀態 = %+v", state(t, b, "a"))
	}
}

func TestInflictResisted(t *testing.T) {
	immune := testFighter("a", "players")
	immune.Immune = []content.Status{content.StatusPoison}
	b := statusBattle(t, inflicter("wolf", "monsters", content.StatusPoison), immune)
	until(b, 4, attack("wolf", "a"))
	if len(b.Statuses("a")) != 0 {
		t.Error("免疫者不應中毒")
	}

	blocker := defender("a")
	blocker.MaxHP = 1000
	b = statusBattle(t, inflicter("wolf", "monsters", content.StatusPoison), blocker)
	until(b, 4, attack("wolf", "a"), Command{ActorID: "a", Kind: CommandBlock})
	if len(b.Statuses("a")) != 0 {
		t.Error("格擋住的命中不應中毒")
	}
}

func comboFighter() Fighter {
	f := testFighter("a", "players")
	f.MaxSP = 100
	f.Skills = []Skill{
		{ID: "first", Attack: Attack{Type: content.Slash, Multiplier: 1, Windup: 3, Recovery: 10}, Cooldown: 100},
		{ID: "second", Attack: Attack{Type: content.Slash, Multiplier: 2, Windup: 10, Recovery: 2}, ComboFrom: []string{"first"}},
	}
	return f
}

func cast(skill string) Command {
	return Command{ActorID: "a", Kind: CommandSkill, SkillID: skill, TargetID: "wolf"}
}

// first 在 tick 4 判定、硬直到 14；窗口 4 → tick 10～14 可接續，前搖 10×0.6 = 6。
func TestComboBoundaries(t *testing.T) {
	tests := []struct {
		at     Tick
		reason RejectReason
		combo  bool
		impact Tick
	}{
		{at: 9, reason: RejectBusy},
		{at: 10, combo: true, impact: 16},
		{at: 13, combo: true, impact: 19},
		{at: 14, combo: true, impact: 20},
		{at: 15, impact: 25},
	}
	for _, tt := range tests {
		wolf := testFighter("wolf", "monsters")
		wolf.MaxHP = 1000
		b := statusBattle(t, comboFighter(), wolf)
		until(b, tt.at-1, cast("first"))
		e, ok := find(b.Step(cast("second")), EventActionStarted, "a")
		if tt.reason != "" {
			if ok {
				t.Errorf("tick %d 不應接受：%+v", tt.at, e)
			}
			continue
		}
		if !ok || e.Combo != tt.combo || e.ImpactTick != tt.impact {
			t.Errorf("tick %d = %+v", tt.at, e)
		}
	}
}

// 硬直尾段只能接續清單中的招式；被打斷的劍技不能接續。
func TestComboRequiresChain(t *testing.T) {
	wolf := testFighter("wolf", "monsters")
	wolf.MaxHP = 1000
	b := statusBattle(t, comboFighter(), wolf)
	until(b, 11, cast("first"))
	if e := b.Step(attack("a", "wolf"))[0]; e.Reason != RejectBusy {
		t.Errorf("普攻不能接續 = %+v", e)
	}

	a := comboFighter()
	a.Skills[0].Attack.Interruptible = true
	a.Skills[0].Attack.Windup = 20
	b = statusBattle(t, a, wolf)
	until(b, 4, cast("first"), attack("wolf", "a"))
	until(b, 10)
	if e := b.Step(cast("second"))[0]; e.Reason != RejectBusy {
		t.Errorf("被打斷後不能接續 = %+v", e)
	}
}

func TestAutoCombo(t *testing.T) {
	a := comboFighter()
	a.Auto = &Auto{Mode: ModeAttack}
	a.Skills[0].Attack.Multiplier = 3 // 先出 first
	wolf := foe("wolf", 5)
	b := statusBattle(t, a, wolf)
	var started []Event
	for b.Tick() < 12 {
		if e, ok := find(b.Step(), EventActionStarted, "a"); ok {
			started = append(started, e)
		}
	}
	if len(started) != 2 || started[1].SkillID != "second" || !started[1].Combo || started[1].Tick != 10 {
		t.Fatalf("自動連擊 = %+v", started)
	}
}

func salve(id string, s content.Status) Item {
	return Item{ID: id, Effect: content.EffectCure, Cures: []content.Status{s}, Windup: 5, Recovery: 3, Cooldown: 20, Quantity: 3}
}

// medic 是自動防禦模式（不攻擊）的角色，只會用道具。
func medicBattle(t *testing.T, items []Item) *Battle {
	t.Helper()
	medic, ally := hero("medic", ModeDefend), hero("ally", ModeAttack)
	medic.Items = items
	ally.BasicAttack, ally.Skills = Attack{Type: content.Slash, Multiplier: 1, Windup: 500}, nil
	return statusBattle(t, medic, ally, foe("wolf", 5))
}

func afflictNow(b *Battle, id string, s content.Status) {
	b.afflicting = append(b.afflicting, affliction{source: b.byID["wolf"], target: b.byID[id], status: s})
	b.afflict()
}

func TestAutoAidsAlly(t *testing.T) {
	bleedPotion := potion(3)
	bleedPotion.Cures = []content.Status{content.StatusBleed}
	tests := []struct {
		name   string
		hp     int // ally 的 HP，上限 100
		status content.Status
		item   string // 期望使用的道具，空代表不使用
	}{
		{"低於門檻就補血", 34, "", "potion"},
		{"剛好門檻不補", 35, "", ""},
		{"解毒", 100, content.StatusPoison, "antidote"},
		{"解麻痺", 100, content.StatusParalysis, "salve"},
		{"出血且低於止血門檻", 59, content.StatusBleed, "potion"},
		{"出血但血量尚可", 60, content.StatusBleed, ""},
	}
	for _, tt := range tests {
		b := medicBattle(t, []Item{bleedPotion, salve("antidote", content.StatusPoison), salve("salve", content.StatusParalysis)})
		b.byID["ally"].HP = tt.hp
		if tt.status != "" {
			afflictNow(b, "ally", tt.status)
		}
		e, ok := find(b.Step(), EventActionStarted, "medic")
		if ok != (tt.item != "") || e.ItemID != tt.item || ok && e.TargetID != "ally" {
			t.Errorf("%s = %+v", tt.name, e)
			continue
		}
		if !ok {
			continue
		}
		events := until(b, 6)
		if _, used := find(events, EventItemUsed, "medic"); !used {
			t.Errorf("%s：未生效 %+v", tt.name, events)
		}
		if tt.status != "" {
			if e, ok := find(events, EventStatusEnded, "ally"); !ok || e.Cause != CauseCured {
				t.Errorf("%s：未解除 %+v", tt.name, events)
			}
		}
	}
}

func TestAidTargetDefeated(t *testing.T) {
	b := medicBattle(t, []Item{potion(1)})
	b.byID["ally"].HP = 10
	b.Step()
	b.fell(b.byID["ally"], "wolf")
	events := until(b, 6)
	if _, used := find(events, EventItemUsed, "medic"); used || b.Quantity("medic", "potion") != 1 {
		t.Fatalf("目標倒地不應消耗：%+v", events)
	}
}

// 同一個目標不重複施用同類道具。
func TestAidNotDuplicated(t *testing.T) {
	one, two, ally := hero("one", ModeDefend), hero("two", ModeDefend), hero("ally", ModeAttack)
	one.Items, two.Items = []Item{potion(1)}, []Item{potion(1)}
	b := statusBattle(t, one, two, ally, foe("wolf", 5))
	b.byID["ally"].HP = 10
	events := b.Step()
	if _, ok := find(events, EventActionStarted, "two"); ok {
		t.Fatalf("第二人不應重複施用：%+v", events)
	}
}

func TestStatusRulesValidation(t *testing.T) {
	bad := []func(*Rules){
		func(r *Rules) { r.Status.Poison.Interval = 0 },
		func(r *Rules) { r.Status.Paralysis.WindupMultiplier = 0.5 },
		func(r *Rules) { r.Status.Stun.Immunity = -1 },
		func(r *Rules) { r.Combo.WindupMultiplier = 0 },
	}
	for i, change := range bad {
		r := statusRules()
		change(&r)
		if _, err := New(r, nil, fixed(0)); err == nil {
			t.Errorf("案例 %d 應回傳錯誤", i)
		}
	}
	a := testFighter("a", "players")
	a.BasicAttack.Inflict, a.BasicAttack.InflictChance = "curse", 1
	if _, err := New(statusRules(), []Fighter{a}, fixed(0)); err == nil {
		t.Error("未知狀態應回傳錯誤")
	}
}
