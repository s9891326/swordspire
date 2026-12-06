package account

import (
	"context"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// spareRapier 在背包放一把細劍（編號 900），耐久為上限的 percent%。
func spareRapier(t *testing.T, s *Characters, store memCharacters, percent int) {
	t.Helper()
	c := store[1]
	e := newEquipment("iron_rapier", *s.content.Items["iron_rapier"].Equipment)
	e.ID, e.Durability = 900, e.MaxDurability*percent/100
	c.Equipment = append(c.Equipment, e)
	store[1] = c
}

func TestStarterWeaponHasDurability(t *testing.T) {
	s, store := newShopper(t, 0)
	w := findMainHand(store[1])
	if w.MaxDurability != s.content.Items[w.ItemID].Equipment.Durability || w.Durability != w.MaxDurability || w.MaxDurability == 0 {
		t.Fatalf("起始武器 = %+v", w)
	}
}

func TestSettleWear(t *testing.T) {
	ctx := context.Background()
	s, store := newShopper(t, 0)
	id := mainHandID(t, store)
	max := findMainHand(store[1]).MaxDurability

	p, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Wear: Wear{EquipmentID: id, Amount: 30}})
	if err != nil || len(p.Broken) != 0 {
		t.Fatalf("磨損: %+v, %v", p, err)
	}
	if w := findMainHand(store[1]); w.Durability != max-30 {
		t.Fatalf("耐久 = %d，預期 %d", w.Durability, max-30)
	}
	sheet, _ := s.Get(ctx, 1)
	if sheet.Unarmed || sheet.MainHand == nil || len(sheet.SkillIDs) == 0 {
		t.Fatalf("有武器的角色 = %+v", sheet)
	}

	// 歸零或引擎回報碎裂：武器永久消失，只回報名稱，之後徒手出戰。
	p, err = s.Settle(ctx, 1, Gain{WeaponID: "rapier", Wear: Wear{EquipmentID: id, Amount: 5, Broken: true}})
	if err != nil || len(p.Broken) != 1 || p.Broken[0] != "鐵製細劍" {
		t.Fatalf("碎裂: %+v, %v", p, err)
	}
	if _, ok := store[1].MainHand(); ok {
		t.Fatal("碎裂的武器還在")
	}
	sheet, _ = s.Get(ctx, 1)
	if !sheet.Unarmed || sheet.MainHand != nil || len(sheet.SkillIDs) != 0 || sheet.WeaponID != "rapier" {
		t.Fatalf("碎裂後 = %+v", sheet)
	}
	// 徒手出戰沒有熟練度；武器已不在時結算磨損不會出錯。
	before := len(sheet.Proficiency)
	if _, err = s.Settle(ctx, 1, Gain{WeaponID: "", Proficiency: 3, Wear: Wear{EquipmentID: id, Amount: 1}}); err != nil {
		t.Fatal(err)
	}
	if after := store[1].Proficiency; len(after) != before || after[""] != 0 {
		t.Fatalf("熟練度 = %v", after)
	}

	// 磨損到 0 一樣碎裂。
	spareRapier(t, s, store, 0)
	c := store[1]
	c.Equipment[len(c.Equipment)-1].Durability = 3
	store[1] = c
	if p, _ = s.Settle(ctx, 1, Gain{WeaponID: "rapier", Wear: Wear{EquipmentID: 900, Amount: 3}}); len(p.Broken) != 1 {
		t.Fatalf("耐久歸零: %+v", p)
	}
}

func TestDurabilityScalesSalvageAndSale(t *testing.T) {
	ctx := context.Background()
	s, store := newShopper(t, 0)
	spareRapier(t, s, store, 100)
	// 全新：細劍配方狼牙 3、野豬獠牙 2，回收 50% 捨去 → 1、1。
	got, ok := s.SalvageOf(store[1].Equipment[len(store[1].Equipment)-1])
	if !ok || len(got) != 2 {
		t.Fatalf("全新的回收 = %+v, %v", got, ok)
	}
	spareRapier2 := func(durability int) {
		c := store[1]
		c.Equipment = c.Equipment[:len(c.Equipment)-1]
		store[1] = c
		spareRapier(t, s, store, durability)
	}
	spareRapier2(50) // 一半耐久：3×0.5×0.5、2×0.5×0.5 都捨去為 0
	half := store[1].Equipment[len(store[1].Equipment)-1]
	if got, ok = s.SalvageOf(half); !ok || len(got) != 0 {
		t.Fatalf("半新的回收 = %+v, %v", got, ok)
	}
	before := store[1].Coins
	sheet, err := s.SellEquipment(ctx, 1, "req-00000001", 900)
	if err != nil {
		t.Fatal(err)
	}
	if want := s.content.Items["iron_rapier"].SellPrice / 2; sheet.Coins-before != want {
		t.Fatalf("半新的收購價 = %d，預期 %d", sheet.Coins-before, want)
	}
}

func TestSturdyRevertKeepsAtLeastOne(t *testing.T) {
	e := Equipment{Durability: 5, MaxDurability: 1980}
	dir := s0Sturdy()
	applyStep(&e, dir, -1, 1800)
	if e.MaxDurability != 1800 || e.Durability != 1 {
		t.Fatalf("還原後 = %+v，目前耐久最少剩 1", e)
	}
	applyStep(&e, dir, 1, 1800)
	if e.MaxDurability != 1980 || e.Durability != 181 {
		t.Fatalf("再強化 = %+v", e)
	}
}

func s0Sturdy() content.EnhanceDirection {
	return content.EnhanceDirection{ID: "sturdy", DurabilityPct: 10}
}
