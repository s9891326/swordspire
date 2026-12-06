package combat

import (
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// gearFighter 是持有耐久為 durability 的武器的角色；碎裂後攻擊 0、普通攻擊倍率 0.5。
func gearFighter(id string, durability int) Fighter {
	f := testFighter(id, "players")
	f.Skills = []Skill{{ID: "slash2", SPCost: 5, Attack: Attack{Type: content.Slash, Multiplier: 2, Windup: 2, Recovery: 2, Hits: 2, HitInterval: 1, Interruptible: true}}}
	f.Gear = &Gear{Durability: durability, Unarmed: Unarmed{
		Strength: 5, Defense: 2,
		BasicAttack: Attack{Type: content.Blunt, Multiplier: 0.5, Windup: 2, Recovery: 2, Interruptible: true},
	}}
	return f
}

func gearBattle(t *testing.T, durability int) *Battle {
	t.Helper()
	rules := testRules()
	rules.BasicWear, rules.SkillWear = 1, 2
	foe := testFighter("m", "monsters")
	foe.MaxHP = 5000
	b, err := New(rules, []Fighter{gearFighter("a", durability), foe}, fixed(0.5))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// drive 推進到 actor 回到可行動，回傳途中所有事件。
func drive(b *Battle, actor string, first ...Command) []Event {
	events := b.Step(first...)
	for i := 0; i < 60; i++ {
		if s, _ := b.State(actor); s.Phase == PhaseReady {
			break
		}
		events = append(events, b.Step()...)
	}
	return events
}

func count(events []Event, kind EventKind) int {
	n := 0
	for _, e := range events {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

func TestWearByCommand(t *testing.T) {
	b := gearBattle(t, 100)
	drive(b, "a", attack("a", "m"))
	if d, broken := b.Durability("a"); d != 99 || broken {
		t.Fatalf("普通攻擊後耐久 = %d、碎裂 = %v，預期 99、false", d, broken)
	}
	drive(b, "a", Command{ActorID: "a", Kind: CommandSkill, SkillID: "slash2", TargetID: "m"})
	if d, _ := b.Durability("a"); d != 97 {
		t.Fatalf("劍技（兩段）只耗 2：耐久 = %d，預期 97", d)
	}
	// 被拒絕的指令不消耗：冷卻不影響這裡，用沒有的劍技。
	b.Step(Command{ActorID: "a", Kind: CommandSkill, SkillID: "none", TargetID: "m"})
	if d, _ := b.Durability("a"); d != 97 {
		t.Fatalf("被拒絕的指令消耗了耐久：%d", d)
	}
	if d, broken := b.Durability("m"); d != 0 || broken {
		t.Fatalf("沒有耐久的參戰者回傳 %d、%v", d, broken)
	}
}

func TestWearSkillOverride(t *testing.T) {
	b := gearBattle(t, 100)
	b.byID["a"].Skills[0].Wear = 5
	drive(b, "a", Command{ActorID: "a", Kind: CommandSkill, SkillID: "slash2", TargetID: "m"})
	if d, _ := b.Durability("a"); d != 95 {
		t.Fatalf("招式覆寫耗損 5：耐久 = %d，預期 95", d)
	}
}

func TestShatterAfterAction(t *testing.T) {
	b := gearBattle(t, 1)
	events := b.Step(attack("a", "m"))
	if d, broken := b.Durability("a"); d != 0 || !broken {
		t.Fatalf("耐久 = %d、碎裂 = %v，預期 0、true（耐久已歸零）", d, broken)
	}
	if count(events, EventWeaponBroken) != 0 || b.byID["a"].unarmed {
		t.Fatal("出手尚未打完就碎裂了")
	}
	// 前搖 3：第 4 個 tick 判定，武器仍是原本的攻擊 20：傷害 = 20 + 5×2 − 防禦 4 = 26。
	var hit Event
	var broken int
	for i := 0; i < 8; i++ {
		for _, e := range b.Step() {
			switch e.Kind {
			case EventHit:
				hit = e
			case EventWeaponBroken:
				broken++
				if e.ActorID != "a" {
					t.Errorf("碎裂事件的行動者 = %q", e.ActorID)
				}
			}
		}
	}
	if hit.Damage != 26 {
		t.Errorf("碎裂前最後一擊傷害 = %d，預期 26（仍用該武器）", hit.Damage)
	}
	if broken != 1 {
		t.Fatalf("碎裂事件 %d 次，預期 1", broken)
	}
	f := b.byID["a"]
	if f.Attack != 0 || f.Defense != 2 || len(f.Skills) != 0 || f.BasicAttack.Multiplier != 0.5 {
		t.Errorf("碎裂後的能力不是徒手：%+v", f.Fighter)
	}
	// 之後的普通攻擊不再耗損。
	drive(b, "a", attack("a", "m"))
	if d, _ := b.Durability("a"); d != 0 {
		t.Errorf("徒手出手後耐久 = %d", d)
	}
	if got := drive(b, "a", Command{ActorID: "a", Kind: CommandSkill, SkillID: "slash2", TargetID: "m"}); got[0].Reason != RejectUnknownSkill {
		t.Errorf("碎裂後劍技應被拒絕：%+v", got[0])
	}
}

func TestShatterWhenInterrupted(t *testing.T) {
	b := gearBattle(t, 2)
	foe := b.byID["m"]
	foe.BasicAttack = Attack{Type: content.Slash, Multiplier: 1, Windup: 1, Recovery: 1}
	// a 出劍技（耗 2 歸零），前搖中被敵人普通攻擊打斷：動作結束時碎裂。
	events := b.Step(Command{ActorID: "a", Kind: CommandSkill, SkillID: "slash2", TargetID: "m"}, attack("m", "a"))
	for i := 0; i < 4; i++ {
		events = append(events, b.Step()...)
	}
	if count(events, EventInterrupted) != 1 {
		t.Fatalf("沒有被打斷：%v", kinds(events))
	}
	if count(events, EventWeaponBroken) != 1 || !b.byID["a"].unarmed {
		t.Fatalf("被打斷後武器應碎裂：%v", kinds(events))
	}
}

func TestGearValidate(t *testing.T) {
	for name, change := range map[string]func(*Fighter){
		"耐久為 0":  func(f *Fighter) { f.Gear.Durability = 0 },
		"徒手攻擊為負": func(f *Fighter) { f.Gear.Unarmed.Attack = -1 },
		"沒有徒手攻擊": func(f *Fighter) { f.Gear.Unarmed.BasicAttack = Attack{} },
	} {
		f := gearFighter("a", 10)
		change(&f)
		if _, err := New(testRules(), []Fighter{f, testFighter("m", "monsters")}, fixed(0.5)); err == nil {
			t.Errorf("%s：應回報錯誤", name)
		}
	}
}

func TestNoGearNoWear(t *testing.T) {
	b := newBattle(t, fixed(0.5), testFighter("a", "players"), testFighter("m", "monsters"))
	drive(b, "a", attack("a", "m"))
	if d, broken := b.Durability("a"); d != 0 || broken {
		t.Fatalf("沒有 Gear 的角色回傳 %d、%v", d, broken)
	}
}
