package combat

import (
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func potion(quantity int) Item {
	return Item{ID: "potion", Effect: content.EffectHeal, Ratio: 0.4, Windup: 5, Recovery: 3, Cooldown: 20, Quantity: quantity}
}

func crystal(quantity int) Item {
	return Item{ID: "crystal", Effect: content.EffectRevive, Ratio: 0.3, Windup: 5, Recovery: 3, Cooldown: 20, Quantity: quantity}
}

func itemRules() Rules {
	r := autoRules()
	r.Auto.PotionHPRatio = 0.35
	return r
}

func drink(actor string) Command {
	return Command{ActorID: actor, Kind: CommandItem, ItemID: "potion"}
}

// 生效在 t+Windup，硬直到 t+Windup+Recovery，冷卻到 t+Cooldown。
func TestItemBoundaries(t *testing.T) {
	a := testFighter("a", "players")
	a.Items = []Item{potion(3)}
	b := newBattle(t, fixed(0.5), a, testFighter("wolf", "monsters"))
	b.byID["a"].HP = 10

	started := b.Step(drink("a")) // tick 1
	if len(started) != 1 || started[0].Kind != EventActionStarted || started[0].ImpactTick != 6 || started[0].TargetID != "a" {
		t.Fatalf("開始 = %+v", started)
	}
	for b.Tick() < 5 {
		if events := b.Step(); len(events) != 0 {
			t.Fatalf("tick %d 不應有事件：%+v", b.Tick(), events)
		}
	}
	if b.Quantity("a", "potion") != 3 || state(t, b, "a").HP != 10 {
		t.Fatal("生效前不應消耗或回復")
	}
	events := b.Step() // tick 6
	e, ok := find(events, EventItemUsed, "a")
	if !ok || e.Healed != 40 || e.TargetHP != 50 || b.Quantity("a", "potion") != 2 {
		t.Fatalf("生效 = %+v，數量 %d", events, b.Quantity("a", "potion"))
	}
	for b.Tick() < 8 {
		b.Step()
	}
	if s := state(t, b, "a"); s.Phase != PhaseRecovery {
		t.Fatalf("tick 8 狀態 = %+v", s)
	}
	b.Step() // tick 9：硬直結束
	if s := state(t, b, "a"); s.Phase != PhaseReady {
		t.Fatalf("tick 9 狀態 = %+v", s)
	}
	for b.Tick() < 19 {
		b.Step()
	}
	// 冷卻自 tick 1 起算 20 個 tick。
	if e := b.Step(drink("a"))[0]; e.Reason != RejectCooldown { // tick 20
		t.Fatalf("tick 20 = %+v", e)
	}
	if e := b.Step(drink("a"))[0]; e.Kind != EventActionStarted { // tick 21
		t.Fatalf("tick 21 = %+v", e)
	}
}

func TestHealCappedAtMaxHP(t *testing.T) {
	a := testFighter("a", "players")
	a.Items = []Item{potion(1)}
	b := newBattle(t, fixed(0.5), a, testFighter("wolf", "monsters"))
	b.byID["a"].HP = 90
	b.Step(drink("a"))
	for b.Tick() < 5 {
		b.Step()
	}
	if e, ok := find(b.Step(), EventItemUsed, "a"); !ok || e.Healed != 10 || e.TargetHP != 100 {
		t.Fatalf("事件 = %+v", e)
	}
	for b.Tick() < 30 {
		b.Step()
	}
	if events := b.Step(drink("a")); events[0].Reason != RejectNoItem {
		t.Errorf("用完後 = %+v", events[0])
	}
}

// 前搖中受擊中斷且不消耗；生效當下的判定不中斷。
func TestItemInterrupted(t *testing.T) {
	tests := []struct {
		name        string
		windup      Tick // 敵人攻擊的前搖；道具在 tick 6 生效
		interrupted bool
	}{
		{"生效前一 tick", 4, true},
		{"生效當下", 5, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, wolf := testFighter("a", "players"), testFighter("wolf", "monsters")
			a.Items = []Item{potion(1)}
			wolf.BasicAttack.Windup = tt.windup
			b := newBattle(t, fixed(0.5), a, wolf)
			b.byID["a"].HP = 50
			events := b.Step(drink("a"), attack("wolf", "a"))
			for b.Tick() < 6 {
				events = append(events, b.Step()...)
			}
			_, interrupted := find(events, EventInterrupted, "a")
			_, used := find(events, EventItemUsed, "a")
			if interrupted != tt.interrupted || used == tt.interrupted {
				t.Fatalf("中斷 %v、生效 %v：%+v", interrupted, used, events)
			}
			if want := map[bool]int{true: 1, false: 0}[tt.interrupted]; b.Quantity("a", "potion") != want {
				t.Errorf("數量 = %d，want %d", b.Quantity("a", "potion"), want)
			}
		})
	}
}

// 生效的同一 tick 被擊倒時道具不生效、不消耗。
func TestItemUserDefeatedAtImpact(t *testing.T) {
	a, wolf := testFighter("a", "players"), testFighter("wolf", "monsters")
	a.Items = []Item{potion(1)}
	wolf.BasicAttack.Windup = 5
	b := newBattle(t, fixed(0.5), a, wolf)
	b.byID["a"].HP = 1
	b.Step(drink("a"), attack("wolf", "a"))
	var events []Event
	for b.Tick() < 6 {
		events = append(events, b.Step()...)
	}
	if _, used := find(events, EventItemUsed, "a"); used || b.Quantity("a", "potion") != 1 {
		t.Fatalf("倒地者不應用到道具：%+v", events)
	}
}

func TestItemRejected(t *testing.T) {
	a, ally, wolf := testFighter("a", "players"), testFighter("b", "players"), testFighter("wolf", "monsters")
	a.Items = []Item{potion(1), crystal(1)}
	b := newBattle(t, fixed(0.5), a, ally, wolf)
	use := func(item, target string) Command {
		return Command{ActorID: "a", Kind: CommandItem, ItemID: item, TargetID: target}
	}
	tests := []struct {
		command Command
		reason  RejectReason
	}{
		{use("none", ""), RejectUnknownItem},
		{use("potion", "wolf"), RejectInvalidTarget},
		{use("crystal", "b"), RejectInvalidTarget},    // 沒倒地
		{use("crystal", "a"), RejectInvalidTarget},    // 自己
		{use("crystal", "wolf"), RejectInvalidTarget}, // 敵人
		{use("crystal", "x"), RejectInvalidTarget},
	}
	for _, tt := range tests {
		if e := b.Step(tt.command)[0]; e.Kind != EventCommandRejected || e.Reason != tt.reason {
			t.Errorf("%+v = %+v", tt.command, e)
		}
	}
}

func TestAutoPotionThreshold(t *testing.T) {
	tests := []struct {
		hp   int
		mode Mode
		use  bool
	}{
		{34, ModeAttack, true},
		{35, ModeAttack, false},
		{34, ModeDefend, true},
	}
	for _, tt := range tests {
		a, ally := hero("a", tt.mode), hero("b", ModeAttack)
		a.MaxHP, a.Items = 100, []Item{potion(1)}
		b := newAIBattle(t, itemRules(), fixed(0.5), a, ally, foe("wolf", 5))
		b.byID["a"].HP = tt.hp
		e, _ := find(b.Step(), EventActionStarted, "a")
		if (e.Command == CommandItem) != tt.use {
			t.Errorf("HP %d %s：%+v", tt.hp, tt.mode, e)
		}
	}
}

// 復活優先於喝藥；同一目標只有一人去救；生效後目標起身且可行動。
func TestAutoRevive(t *testing.T) {
	a, c, down := hero("a", ModeAttack), hero("c", ModeAttack), hero("down", ModeAttack)
	a.MaxHP, down.MaxHP = 100, 101
	a.Items = []Item{crystal(1), potion(1)}
	c.Items = []Item{crystal(1)}
	b := newAIBattle(t, itemRules(), fixed(0.5), a, c, down, foe("wolf", 50))
	b.byID["a"].HP = 10
	b.byID["down"].State = State{SP: 7, Phase: PhaseDefeated}

	events := b.Step()
	if e, _ := find(events, EventActionStarted, "a"); e.ItemID != "crystal" || e.TargetID != "down" {
		t.Fatalf("a = %+v", e)
	}
	if e, _ := find(events, EventActionStarted, "c"); e.Command == CommandItem {
		t.Fatalf("c 不應重複救人：%+v", e)
	}
	for b.Tick() < 6 {
		events = b.Step()
	}
	e, ok := find(events, EventItemUsed, "a")
	// 101 × 0.3 四捨五入。
	if s := state(t, b, "down"); !ok || e.TargetHP != 30 || s.HP != 30 || s.Phase != PhaseReady {
		t.Fatalf("事件 %+v，狀態 %+v", e, s)
	}
	if b.Quantity("a", "crystal") != 0 || b.Quantity("c", "crystal") != 1 {
		t.Error("只應消耗施用者的一個")
	}
}

// 施用者被打斷後，其他人可以接手救同一個目標。
func TestReviveAfterInterrupt(t *testing.T) {
	a, down := testFighter("a", "players"), testFighter("down", "players")
	c := testFighter("c", "players")
	a.Items, c.Items = []Item{crystal(1)}, []Item{crystal(1)}
	wolf := testFighter("wolf", "monsters")
	wolf.BasicAttack.Windup = 2
	b := newBattle(t, fixed(0.5), a, c, down, wolf)
	b.byID["down"].State = State{Phase: PhaseDefeated}
	revive := func(actor string) Command {
		return Command{ActorID: actor, Kind: CommandItem, ItemID: "crystal", TargetID: "down"}
	}
	events := b.Step(revive("a"), revive("c"), attack("wolf", "a"))
	if e, _ := find(events, EventCommandRejected, "c"); e.Reason != RejectInvalidTarget {
		t.Fatalf("c = %+v", events)
	}
	b.Step()
	b.Step() // tick 3：a 被打斷
	if e := b.Step(revive("c"))[0]; e.Kind != EventActionStarted {
		t.Errorf("接手 = %+v", e)
	}
}

func TestItemFromContent(t *testing.T) {
	def := content.Item{ID: "x", Consumable: &content.Consumable{Effect: content.EffectCure, Cures: []content.Status{content.StatusPoison}, Windup: 1}}
	if item, ok := ItemFromContent(def, 1); !ok || item.validate() != nil {
		t.Errorf("解除狀態的道具 = %+v", item)
	}
	if _, ok := ItemFromContent(content.Item{ID: "pelt"}, 1); ok {
		t.Error("素材不是戰鬥道具")
	}
	def.Consumable = &content.Consumable{Effect: content.EffectHeal, Ratio: 0.4, Windup: 5}
	if _, ok := ItemFromContent(def, 0); ok {
		t.Error("數量 0 不帶進戰鬥")
	}
}

func TestItemValidation(t *testing.T) {
	bad := potion(1)
	bad.Windup = 0
	for _, items := range [][]Item{{bad}, {potion(1), potion(1)}} {
		a := testFighter("a", "players")
		a.Items = items
		if _, err := New(testRules(), []Fighter{a}, fixed(0)); err == nil {
			t.Errorf("%+v 應回傳錯誤", items)
		}
	}
}
