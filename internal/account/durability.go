package account

import "github.com/s9891326/swordspire/internal/content"

// MainHand 回傳穿在主手的武器；主手空著（武器碎裂後）時第二個值為 false。
func (c Character) MainHand() (Equipment, bool) {
	for _, e := range c.Equipment {
		if e.Slot == SlotMainHand {
			return e, true
		}
	}
	return Equipment{}, false
}

// worn 回傳 value 依目前耐久 ÷ 上限折算的結果（無條件捨去）；沒有耐久的裝備原值回傳。
// 用於分解回收量與收購價（CRF-10），避免快碎的武器拿去回收。
func (e Equipment) worn(value int) int {
	if e.MaxDurability <= 0 {
		return value
	}
	return value * e.Durability / e.MaxDurability
}

// DurabilityLow 回報這件裝備的耐久是否低到要警告。
func (e Equipment) DurabilityLow(r content.DurabilityRules) bool {
	return e.MaxDurability > 0 && r.Warn(e.Durability, e.MaxDurability)
}

// displayName 是裝備的顯示名稱：命名鑄劍用自訂名稱，其他用道具名稱。
func (s *Characters) displayName(e Equipment) string {
	if e.Name != "" {
		return e.Name
	}
	return s.content.Items[e.ItemID].Name
}

// Wear 是一場戰鬥（或一關）對主手武器造成的磨損。
type Wear struct {
	// EquipmentID 是出戰時主手武器的裝備編號；0 代表徒手出戰，沒有武器可磨損。
	EquipmentID int64
	// Amount 是消耗的耐久；Broken 為 true 代表武器已碎裂，不論剩餘耐久都永久移除。
	Amount int
	Broken bool
}

// wear 把磨損套用到 c 上，回傳碎裂的武器名稱（沒有碎裂時為空）。
// 武器已不在角色身上（賣出、分解）時略過。
func (s *Characters) wear(c *Character, w Wear) string {
	if w.EquipmentID == 0 {
		return ""
	}
	for i := range c.Equipment {
		e := &c.Equipment[i]
		if e.ID != w.EquipmentID || e.MaxDurability <= 0 {
			continue
		}
		e.Durability = max(0, e.Durability-w.Amount)
		if e.Durability > 0 && !w.Broken {
			return ""
		}
		name := s.displayName(*e)
		c.Equipment = append(c.Equipment[:i], c.Equipment[i+1:]...)
		return name
	}
	return ""
}
