package account

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/s9891326/swordspire/internal/content"
)

// recipeFor 回傳產出 itemID 的配方；有多條時取 ID 最小的，沒有時 ok 為 false。
func (s *Characters) recipeFor(itemID string) (content.Recipe, bool) {
	var best content.Recipe
	found := false
	for _, r := range s.content.Recipes {
		if r.ItemID == itemID && (!found || strings.Compare(r.ID, best.ID) < 0) {
			best, found = r, true
		}
	}
	return best, found
}

// Salvage 回傳分解 itemID 能拆回的素材；不能分解（沒有配方、或拆不出素材）時 ok 為 false。
func (s *Characters) Salvage(itemID string) ([]content.ItemStack, bool) {
	r, ok := s.recipeFor(itemID)
	if !ok {
		return nil, false
	}
	out := content.Salvage(r, s.content.Character.SalvageRatio)
	return out, len(out) > 0
}

// SalvageOf 回傳分解這件裝備能拆回的素材：武器再乘上目前耐久 ÷ 上限（無條件捨去，CRF-10）。
func (s *Characters) SalvageOf(e Equipment) ([]content.ItemStack, bool) {
	r, ok := s.recipeFor(e.ItemID)
	if !ok || len(content.Salvage(r, s.content.Character.SalvageRatio)) == 0 {
		return nil, false // 這種裝備不能分解
	}
	fraction := 1.0
	if e.MaxDurability > 0 {
		fraction = float64(e.Durability) / float64(e.MaxDurability)
	}
	return content.Salvage(r, s.content.Character.SalvageRatio*fraction), true
}

// Dismantle 把背包裡的裝備 equipmentID 分解，依產出它的配方拆回部分素材；穿在身上的要先卸下。
// 同一個 requestID 只會執行一次，重送回傳目前的角色。
func (s *Characters) Dismantle(ctx context.Context, accountID int64, requestID string, equipmentID int64) (Sheet, error) {
	if err := checkTrade(requestID, 1); err != nil {
		return Sheet{}, err
	}
	c, err := s.store.UpdateCharacterOnce(ctx, accountID, requestID, func(c *Character) error {
		i := slices.IndexFunc(c.Equipment, func(e Equipment) bool { return e.ID == equipmentID })
		if i < 0 {
			return &InputError{Message: "沒有這件裝備"}
		}
		e := c.Equipment[i]
		if e.Slot != SlotNone {
			return &InputError{Message: "穿在身上的裝備不能分解，請先卸下"}
		}
		if e.Locked {
			return errLocked(s.content.Items[e.ItemID].Name)
		}
		back, ok := s.SalvageOf(e)
		if !ok {
			return &InputError{Message: "這件裝備不能分解"}
		}
		if c.Items == nil {
			c.Items = map[string]int{}
		}
		for _, m := range back {
			c.Items[m.ItemID] += m.Quantity
		}
		c.Equipment = slices.Delete(c.Equipment, i, i+1)
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("分解裝備: %w", err)
	}
	return s.sheet(c)
}
