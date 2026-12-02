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
	out := s.content.Character.Upkeep.Salvage(r)
	return out, len(out) > 0
}

// RepairCost 是把裝備 e 修到耐久全滿的晶幣；沒有損耗或不能修理時為 0。
func (s *Characters) RepairCost(e Equipment) int {
	return s.content.Character.Upkeep.RepairCost(e.MaxDurability-e.Durability, e.Enhance)
}

// Repair 用晶幣把裝備 equipmentID 的耐久修到全滿；equipmentID 為 0 時修理全部有損耗的裝備。
// 同一個 requestID 只會執行一次，重送回傳目前的角色。
func (s *Characters) Repair(ctx context.Context, accountID int64, requestID string, equipmentID int64) (Sheet, error) {
	if err := checkTrade(requestID, 1); err != nil {
		return Sheet{}, err
	}
	if s.content.Character.Upkeep.RepairCoinsPerPoint <= 0 {
		return Sheet{}, &InputError{Message: "目前不能修理"}
	}
	c, err := s.store.UpdateCharacterOnce(ctx, accountID, requestID, func(c *Character) error {
		var targets []*Equipment
		for i := range c.Equipment {
			e := &c.Equipment[i]
			if (equipmentID == 0 || e.ID == equipmentID) && e.Durability < e.MaxDurability {
				targets = append(targets, e)
			}
		}
		if len(targets) == 0 {
			if equipmentID != 0 && !slices.ContainsFunc(c.Equipment, func(e Equipment) bool { return e.ID == equipmentID }) {
				return &InputError{Message: "沒有這件裝備"}
			}
			return &InputError{Message: "沒有需要修理的裝備"}
		}
		cost := 0
		for _, e := range targets {
			cost += s.RepairCost(*e)
		}
		if c.Coins < cost {
			return &InputError{Message: "晶幣不足"}
		}
		c.Coins -= cost
		for _, e := range targets {
			e.Durability = e.MaxDurability
		}
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("修理裝備: %w", err)
	}
	return s.sheet(c)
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
		back, ok := s.Salvage(e.ItemID)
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
