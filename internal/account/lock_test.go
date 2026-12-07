package account

import (
	"context"
	"slices"
	"testing"
)

func TestLockBlocksSellAndDismantle(t *testing.T) {
	ctx := context.Background()
	s, _ := newShopper(t, 1000)
	sheet, err := s.Buy(ctx, 1, "req-00000001", "iron_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	sword := sheet.Equipment[len(sheet.Equipment)-1]

	// 鎖定與重複鎖定都成功。
	for range 2 {
		if sheet, err = s.SetEquipmentLock(ctx, 1, sword.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SellEquipment(ctx, 1, "req-00000002", sword.ID); err == nil {
		t.Error("賣出鎖定的裝備應被拒絕")
	}
	if _, err := s.Dismantle(ctx, 1, "req-00000003", sword.ID); err == nil {
		t.Error("分解鎖定的裝備應被拒絕")
	}
	if _, err := s.SetEquipmentLock(ctx, 1, sword.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SellEquipment(ctx, 1, "req-00000004", sword.ID); err != nil {
		t.Errorf("解鎖後賣出 = %v", err)
	}
	if _, err := s.SetEquipmentLock(ctx, 1, 9999, true); err == nil {
		t.Error("鎖定不存在的裝備應被拒絕")
	}
}

func TestItemLock(t *testing.T) {
	ctx := context.Background()
	s, _ := newShopper(t, 0)
	sheet, err := s.SetItemLock(ctx, 1, "healing_potion", true)
	if err != nil || !slices.Equal(sheet.LockedItems, []string{"healing_potion"}) {
		t.Fatalf("鎖定 = %v, %v", sheet.LockedItems, err)
	}
	if _, err := s.SellItem(ctx, 1, "req-00000001", "healing_potion", 1); err == nil {
		t.Error("賣出鎖定的道具應被拒絕")
	}
	if _, err := s.SetItemLock(ctx, 1, "not_owned", true); err == nil {
		t.Error("鎖定沒有的道具應被拒絕")
	}
	sheet, err = s.SetItemLock(ctx, 1, "healing_potion", false)
	if err != nil || len(sheet.LockedItems) != 0 {
		t.Fatalf("解鎖 = %v, %v", sheet.LockedItems, err)
	}
	if _, err := s.SellItem(ctx, 1, "req-00000002", "healing_potion", 1); err != nil {
		t.Errorf("解鎖後賣出 = %v", err)
	}
}
