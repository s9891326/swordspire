package battle

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/content"
)

// gearRoom 建立一趟一擊過關、持有耐久 durability 的細劍的爬塔，停在第一個整備點。
func gearRoom(t *testing.T, durability int, rc *recorder) (*Room, chan time.Time, *Subscriber, Intermission) {
	t.Helper()
	c := projectContent(t)
	c.Rules.RestMinTicks = 0
	hero := strongHero(c, rc.settle)
	hero.Weapon = &HeroWeapon{EquipmentID: 7, Name: "鐵製細劍", Durability: durability, MaxDurability: 1100, Attack: 8}
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, content.StyleMixed)
	snapshot(t, s)
	_, im := toRest(t, r, ticks, s)
	return r, ticks, s, im
}

func TestWeaponWearSettled(t *testing.T) {
	rc := &recorder{}
	_, _, _, im := gearRoom(t, 1000, rc)
	res := rc.all()
	if len(res) != 1 || res[0].WeaponID != "rapier" || res[0].EquipmentID != 7 || res[0].Wear <= 0 || res[0].Broken {
		t.Fatalf("結算 = %+v", res)
	}
	g := im.Gear
	if g == nil || g.Weapon.Name != "鐵製細劍" || g.Weapon.Durability != 1000-res[0].Wear || g.Weapon.MaxDurability != 1100 || g.Weapon.Low {
		t.Fatalf("整備點的裝備 = %+v（扣了 %d）", g, res[0].Wear)
	}
}

func TestWeaponBreaksAndFightsBareHanded(t *testing.T) {
	rc := &recorder{}
	r, ticks, s, im := gearRoom(t, 1, rc)
	res := rc.all()
	if len(res) != 1 || !res[0].Broken || res[0].EquipmentID != 7 || res[0].Wear != 1 {
		t.Fatalf("碎裂的結算 = %+v", res)
	}
	if im.Gear == nil || !im.Gear.Weapon.Broken || im.Gear.Weapon.Name != "拳頭" {
		t.Fatalf("整備點顯示 = %+v", im.Gear)
	}
	if err := r.Continue(context.Background()); err != nil {
		t.Fatal(err)
	}
	// 下一關徒手出戰：結算不帶武器，也不再磨損。
	toRest(t, r, ticks, s)
	res = rc.all()
	if len(res) != 2 || res[1].WeaponID != "" || res[1].EquipmentID != 0 || res[1].Wear != 0 || res[1].Broken {
		t.Fatalf("徒手結算 = %+v", res)
	}
}

func TestEquipAtRest(t *testing.T) {
	ctx := context.Background()
	rc := &recorder{}
	r, ticks, s, _ := gearRoom(t, 1000, rc)
	spare := Spare{EquipmentID: 9, Name: "鐵製細劍", Slot: "main_hand", Weapon: "細劍", Durability: 1800, MaxDurability: 1800}
	var asked []int64
	r.heroes[0].Equip = func(_ context.Context, id int64, slot string) (Hero, error) {
		asked = append(asked, id)
		if id != 9 {
			return Hero{}, &EquipError{Message: "沒有這件裝備"}
		}
		h := r.heroes[0]
		h.Weapon = &HeroWeapon{EquipmentID: 9, Name: "鐵製細劍", Durability: 1100, MaxDurability: 1100, Attack: 8}
		h.Spares = nil
		return h, nil
	}
	r.heroes[0].Spares = []Spare{spare}

	var rejected *EquipError
	if err := r.Equip(ctx, PlayerID(0), 5, "main_hand"); !errors.As(err, &rejected) {
		t.Fatalf("被拒絕的換裝 = %v", err)
	}
	if err := r.Equip(ctx, "p9", 9, "main_hand"); !errors.Is(err, ErrNoPlayer) {
		t.Fatalf("不存在的角色 = %v", err)
	}
	drain(t, s)
	for range 2 { // 重送：裝備編號固定，結果相同
		if err := r.Equip(ctx, PlayerID(0), 9, "main_hand"); err != nil {
			t.Fatal(err)
		}
	}
	im := receive(t, s).Data.(Intermission)
	if im.Gear.Weapon.Durability != 1100 || len(im.Gear.Spares) != 0 {
		t.Fatalf("換裝後 = %+v", im.Gear)
	}
	drain(t, s)
	if err := r.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	toRest(t, r, ticks, s)
	if res := rc.all(); res[len(res)-1].EquipmentID != 9 {
		t.Fatalf("下一關結算的武器 = %+v", res[len(res)-1])
	}
	if err := r.Equip(ctx, PlayerID(0), 9, "main_hand"); err != nil && !errors.Is(err, ErrNotResting) {
		t.Fatalf("整備點換裝 = %v", err)
	}
}

func TestEquipRejectedInFight(t *testing.T) {
	c := projectContent(t)
	hero := testHero(c, "rapier")
	hero.Equip = func(context.Context, int64, string) (Hero, error) { return hero, nil }
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, _ := run(t, room)
	if err := r.Equip(context.Background(), PlayerID(0), 1, "main_hand"); !errors.Is(err, ErrNotResting) {
		t.Fatalf("戰鬥中換裝 = %v", err)
	}
	plain := testHero(c, "rapier")
	room, err = New(c, []Hero{plain}, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, _ = run(t, room)
	if err := r.Equip(context.Background(), PlayerID(0), 1, "main_hand"); !errors.Is(err, ErrNotResting) {
		t.Fatalf("沒有換裝設定且在戰鬥中 = %v", err)
	}
}

func TestBareHandedFromStart(t *testing.T) {
	c := projectContent(t)
	hero := strongHero(c, nil)
	hero.WeaponID, hero.SkillIDs = "", nil
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, _ := run(t, room)
	s := join(t, r, content.StyleMixed)
	snap := snapshot(t, s)
	if w := snap.Fighters[0].Weapon; w == nil || !w.Broken {
		t.Fatalf("徒手出戰的顯示 = %+v", w)
	}
	c.Rules.Fist = nil
	if _, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(1, 1))); !errors.Is(err, ErrUnknownWeapon) {
		t.Fatalf("沒有拳頭設定 = %v", err)
	}
}

// 連續推進中武器碎裂時，整備點停下並註明原因。
func TestAdvanceStopsWhenWeaponBreaks(t *testing.T) {
	c := projectContent(t)
	c.Rules.AdvanceStages, c.Rules.StageEventChance = 5, 0
	rc := &recorder{}
	hero := strongHero(c, rc.settle)
	hero.Weapon = &HeroWeapon{EquipmentID: 7, Name: "鐵製細劍", Durability: 4, MaxDurability: 1100, Attack: 8}
	r, ticks, s, _, first := advanceRoom(t, c, hero, 1)
	if first.Gear == nil || first.Gear.Weapon.Broken {
		t.Fatalf("第一關後 = %+v", first.Gear)
	}
	if err := r.Advance(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, im := collectRest(t, r, ticks, s)
	if im.Advance == nil || im.Advance.Reason != StopWeapon || !im.Gear.Weapon.Broken {
		t.Fatalf("停下的整備點 = %+v %+v", im.Advance, im.Gear)
	}
	if im.Advance.Stages >= c.Rules.AdvanceStages {
		t.Fatalf("推進 %d 關，應在碎裂時停下", im.Advance.Stages)
	}
	last := rc.all()[len(rc.all())-1]
	if !last.Broken {
		t.Fatalf("最後一關結算 = %+v", last)
	}
}

// 連續推進中有隊員武器耐久低於警告比例時，整備點停下並註明原因。
func TestAdvanceStopsWhenWeaponLow(t *testing.T) {
	c := projectContent(t)
	c.Rules.AdvanceStages, c.Rules.StageEventChance = 5, 0
	hero := strongHero(c, (&recorder{}).settle)
	// 上限 1000、目前 150（15%）低於 warn_percent；單關磨損遠小於耐久，不會碎裂。
	hero.Weapon = &HeroWeapon{EquipmentID: 7, Name: "鐵製細劍", Durability: 150, MaxDurability: 1000, Attack: 8}
	r, ticks, s, _, _ := advanceRoom(t, c, hero, 1)
	if err := r.Advance(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, im := collectRest(t, r, ticks, s)
	if im.Advance == nil || im.Advance.Reason != StopWeaponLow || im.Advance.Stages != 1 || im.Gear.Weapon.Broken {
		t.Fatalf("停下的整備點 = %+v %+v", im.Advance, im.Gear)
	}
}
