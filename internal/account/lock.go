package account

import (
	"context"
	"fmt"
	"slices"
)

// errLocked 是對已鎖定的裝備或道具做賣出、分解、消耗時的提示。
func errLocked(name string) error {
	return &InputError{Message: fmt.Sprintf("%s已鎖定，請先解鎖", name)}
}

// itemLocked 回報道具 ID 是否已鎖定。
func (c *Character) itemLocked(id string) bool {
	return slices.Contains(c.LockedItems, id)
}

// SetEquipmentLock 鎖定或解鎖一件裝備；重複設定不會出錯。
func (s *Characters) SetEquipmentLock(ctx context.Context, accountID, equipmentID int64, locked bool) (Sheet, error) {
	c, err := s.store.UpdateCharacter(ctx, accountID, func(c *Character) error {
		i := slices.IndexFunc(c.Equipment, func(e Equipment) bool { return e.ID == equipmentID })
		if i < 0 {
			return &InputError{Message: "沒有這件裝備"}
		}
		c.Equipment[i].Locked = locked
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("鎖定裝備: %w", err)
	}
	return s.sheet(c)
}

// SetItemLock 鎖定或解鎖背包裡的一種素材或消耗品；重複設定不會出錯。
func (s *Characters) SetItemLock(ctx context.Context, accountID int64, itemID string, locked bool) (Sheet, error) {
	c, err := s.store.UpdateCharacter(ctx, accountID, func(c *Character) error {
		if c.Items[itemID] <= 0 {
			return &InputError{Message: "背包裡沒有這個道具"}
		}
		has := c.itemLocked(itemID)
		switch {
		case locked && !has:
			c.LockedItems = append(slices.Clone(c.LockedItems), itemID)
			slices.Sort(c.LockedItems)
		case !locked && has:
			c.LockedItems = slices.DeleteFunc(slices.Clone(c.LockedItems), func(id string) bool { return id == itemID })
		}
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("鎖定道具: %w", err)
	}
	return s.sheet(c)
}
