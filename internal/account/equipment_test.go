package account

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// slotsOf 依裝備欄回傳穿著的道具 ID。
func slotsOf(sheet Sheet) map[Slot]string {
	out := map[Slot]string{}
	for _, e := range sheet.Equipment {
		if e.Slot != SlotNone {
			out[e.Slot] = e.ItemID
		}
	}
	return out
}

func TestStarterAndEquip(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newCharacters(t)
	sheet, err := s.Create(ctx, 1, "小雪", "sword_shield")
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Stats.Attack != 8 || sheet.Stats.Defense != 4 || sheet.Items["healing_potion"] != 3 || sheet.Items["revive_crystal"] != 1 {
		t.Fatalf("起始角色 = %+v", sheet)
	}

	// 取得飾品兩件與另一把武器；裝備是各自獨立的實例。
	if _, err := s.Settle(ctx, 1, Gain{WeaponID: "sword_shield", Items: map[string]int{"fang_charm": 2, "iron_rapier": 1}}); err != nil {
		t.Fatal(err)
	}
	sheet, err = s.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, stacked := sheet.Items["fang_charm"]; stacked {
		t.Fatal("裝備不可堆疊")
	}
	ids := func(itemID string) []int64 {
		var out []int64
		for _, e := range sheet.Equipment {
			if e.ItemID == itemID {
				out = append(out, e.ID)
			}
		}
		return out
	}
	charms := ids("fang_charm")
	if len(charms) != 2 || charms[0] == charms[1] {
		t.Fatalf("飾品 = %v", charms)
	}
	rapier, shield, armor := ids("iron_rapier")[0], ids("wooden_shield")[0], ids("padded_armor")[0]

	apply := func(id int64, slot Slot) {
		t.Helper()
		if sheet, err = s.Equip(ctx, 1, id, slot); err != nil {
			t.Fatal(err)
		}
	}
	apply(charms[0], SlotAccessory1)
	apply(charms[1], SlotAccessory2)
	if sheet.Stats.Strength != 8 {
		t.Errorf("兩件護符後力量 = %d", sheet.Stats.Strength)
	}
	apply(charms[0], SlotAccessory2) // 移欄位，原本的退回背包
	if got := slotsOf(sheet); got[SlotAccessory1] != "" || sheet.Stats.Strength != 6 {
		t.Errorf("移動後 = %v，力量 %d", got, sheet.Stats.Strength)
	}
	apply(armor, SlotNone)
	if sheet.Stats.Defense != 2 {
		t.Errorf("卸下護衣後防禦 = %d", sheet.Stats.Defense)
	}
	apply(rapier, SlotMainHand)
	if got := slotsOf(sheet); sheet.WeaponID != "rapier" || got[SlotOffHand] != "" || sheet.Stats.Defense != 0 ||
		!slices.Equal(sheet.SkillIDs, []string{"meteor_thrust"}) {
		t.Errorf("換細劍後 = %v %+v", got, sheet)
	}

	rejected := []struct {
		name string
		id   int64
		slot Slot
	}{
		{"沒有這件", 999, SlotBody},
		{"部位不符", armor, SlotAccessory1},
		{"副手不合武器", shield, SlotOffHand},
		{"主手不能卸下", rapier, SlotNone},
		{"未知欄位", armor, Slot("head")},
	}
	for _, tt := range rejected {
		var input *InputError
		if _, err := s.Equip(ctx, 1, tt.id, tt.slot); !errors.As(err, &input) {
			t.Errorf("%s：err = %v", tt.name, err)
		}
	}
}

func TestSettleConsumesItems(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newCharacters(t)
	if _, err := s.Create(ctx, 1, "小雪", "rapier"); err != nil {
		t.Fatal(err)
	}
	// 用量超過持有量時歸零，不變成負數。
	if _, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Used: map[string]int{"healing_potion": 2, "revive_crystal": 5}}); err != nil {
		t.Fatal(err)
	}
	sheet, err := s.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sheet.Items["revive_crystal"]; ok || sheet.Items["healing_potion"] != 1 {
		t.Errorf("道具 = %v", sheet.Items)
	}
}

// 武器耐久：戰鬥消耗主手武器，不低於 0；歸零後攻擊力打折，副手與防具不受影響。
func TestWeaponWear(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newCharacters(t)
	sheet, err := s.Create(ctx, 1, "小雪", "sword_shield")
	if err != nil {
		t.Fatal(err)
	}
	var max int
	for _, e := range sheet.Equipment {
		if e.Slot == SlotMainHand {
			max = e.MaxDurability
		}
	}

	p, err := s.Settle(ctx, 1, Gain{WeaponID: "sword_shield", Wear: 30})
	if err != nil {
		t.Fatal(err)
	}
	if p.Durability != max-30 || p.MaxDurability != max {
		t.Errorf("耐久 = %d/%d，want %d/%d", p.Durability, p.MaxDurability, max-30, max)
	}
	if sheet, _ = s.Get(ctx, 1); sheet.Stats.Attack != 8 {
		t.Errorf("還有耐久時攻擊力 = %d，want 8", sheet.Stats.Attack)
	}

	p, err = s.Settle(ctx, 1, Gain{WeaponID: "sword_shield", Wear: max * 2})
	if err != nil {
		t.Fatal(err)
	}
	if p.Durability != 0 {
		t.Errorf("耐久 = %d，want 0（不低於 0）", p.Durability)
	}
	if sheet, _ = s.Get(ctx, 1); sheet.Stats.Attack != 4 || sheet.Stats.Defense != 4 {
		t.Errorf("損壞後攻擊 %d、防禦 %d，want 4、4", sheet.Stats.Attack, sheet.Stats.Defense)
	}
}

// 穿在身上的飾品特效合併進能力值，放在背包的不算；迴避率合併後不超過 1。
func TestAccessoryEffects(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newCharacters(t)
	if _, err := s.Create(ctx, 1, "小雪", "sword_shield"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Settle(ctx, 1, Gain{WeaponID: "sword_shield", Items: map[string]int{"wind_ring": 1, "calm_pendant": 1, "riposte_badge": 1}}); err != nil {
		t.Fatal(err)
	}
	sheet, err := s.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Stats.Effects != (content.Effects{}) {
		t.Fatalf("放在背包的飾品不應生效：%+v", sheet.Stats.Effects)
	}
	id := func(itemID string) int64 {
		for _, e := range sheet.Equipment {
			if e.ItemID == itemID {
				return e.ID
			}
		}
		t.Fatalf("沒有 %s", itemID)
		return 0
	}
	ring, pendant, badge := id("wind_ring"), id("calm_pendant"), id("riposte_badge")
	baseAgility := sheet.Stats.Agility
	if sheet, err = s.Equip(ctx, 1, ring, SlotAccessory1); err != nil {
		t.Fatal(err)
	}
	if sheet, err = s.Equip(ctx, 1, pendant, SlotAccessory2); err != nil {
		t.Fatal(err)
	}
	if got, want := sheet.Stats.Effects, (content.Effects{DodgeChance: 0.08, SPRegen: 3}); got != want {
		t.Errorf("特效 = %+v，want %+v", got, want)
	}
	if sheet.Stats.Agility != baseAgility+1 { // 疾風指環敏捷 +1
		t.Errorf("敏捷 = %d，want %d", sheet.Stats.Agility, baseAgility+1)
	}
	// 換上反擊徽章會擠掉靜息墜飾。
	if sheet, err = s.Equip(ctx, 1, badge, SlotAccessory2); err != nil {
		t.Fatal(err)
	}
	if got, want := sheet.Stats.Effects, (content.Effects{DodgeChance: 0.08, ParryAttack: 0.25, ParryDuration: 30}); got != want {
		t.Errorf("換裝後特效 = %+v，want %+v", got, want)
	}
	if sheet, err = s.Equip(ctx, 1, ring, SlotNone); err != nil {
		t.Fatal(err)
	}
	if sheet.Stats.Effects.DodgeChance != 0 {
		t.Errorf("卸下後迴避加成 = %v，want 0", sheet.Stats.Effects.DodgeChance)
	}
}
