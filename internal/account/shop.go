package account

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/s9891326/swordspire/internal/content"
)

// maxTrade 是一次買賣的數量上限。
const maxTrade = 99

// 請求編號由客戶端產生，用來讓同一筆買賣重送時不重複執行。
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

// ShopItem 是商店販售的一項道具。
type ShopItem struct {
	Item  content.Item
	Price int
}

// Shop 依道具 ID 排序列出商店販售的道具（買價大於 0）。
func (s *Characters) Shop() []ShopItem {
	var out []ShopItem
	for _, item := range s.content.Items {
		if item.Price > 0 {
			out = append(out, ShopItem{Item: item, Price: item.Price})
		}
	}
	slices.SortFunc(out, func(a, b ShopItem) int { return strings.Compare(a.Item.ID, b.Item.ID) })
	return out
}

// Buy 以晶幣向商店買 quantity 個道具；裝備每件是新的實例。
// 同一個 requestID 只會執行一次，重送回傳目前的角色。
func (s *Characters) Buy(ctx context.Context, accountID int64, requestID, itemID string, quantity int) (Sheet, error) {
	if err := checkTrade(requestID, quantity); err != nil {
		return Sheet{}, err
	}
	item, ok := s.content.Items[itemID]
	if !ok || item.Price <= 0 {
		return Sheet{}, &InputError{Message: "商店沒有販售這個道具"}
	}
	c, err := s.store.UpdateCharacterOnce(ctx, accountID, requestID, func(c *Character) error {
		cost := item.Price * quantity
		if c.Coins < cost {
			return &InputError{Message: "晶幣不足"}
		}
		c.Coins -= cost
		if item.Equipment == nil {
			if c.Items == nil {
				c.Items = map[string]int{}
			}
			c.Items[itemID] += quantity
			return nil
		}
		for range quantity {
			c.Equipment = append(c.Equipment, newEquipment(itemID, *item.Equipment))
			// 主手空著（徒手）時，買到的第一把武器直接裝上。
			if _, armed := c.MainHand(); !armed && item.Equipment.Slot == content.SlotMainHand {
				s.place(c, len(c.Equipment)-1, SlotMainHand, item.Equipment)
			}
		}
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("購買道具: %w", err)
	}
	return s.sheet(c)
}

// SellItem 賣出 quantity 個素材或消耗品。
func (s *Characters) SellItem(ctx context.Context, accountID int64, requestID, itemID string, quantity int) (Sheet, error) {
	if err := checkTrade(requestID, quantity); err != nil {
		return Sheet{}, err
	}
	item, ok := s.content.Items[itemID]
	if !ok || item.Kind == content.KindEquipment || item.SellPrice <= 0 {
		return Sheet{}, &InputError{Message: "商店不收購這個道具"}
	}
	c, err := s.store.UpdateCharacterOnce(ctx, accountID, requestID, func(c *Character) error {
		if c.itemLocked(itemID) {
			return errLocked(item.Name)
		}
		if c.Items[itemID] < quantity {
			return &InputError{Message: "道具數量不足"}
		}
		c.Items[itemID] -= quantity
		c.Coins += item.SellPrice * quantity
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("賣出道具: %w", err)
	}
	return s.sheet(c)
}

// SellEquipment 賣出一件放在背包的裝備；穿在身上的要先卸下。
func (s *Characters) SellEquipment(ctx context.Context, accountID int64, requestID string, equipmentID int64) (Sheet, error) {
	if err := checkTrade(requestID, 1); err != nil {
		return Sheet{}, err
	}
	c, err := s.store.UpdateCharacterOnce(ctx, accountID, requestID, func(c *Character) error {
		i := slices.IndexFunc(c.Equipment, func(e Equipment) bool { return e.ID == equipmentID })
		if i < 0 {
			return &InputError{Message: "沒有這件裝備"}
		}
		e := c.Equipment[i]
		switch {
		case e.Slot != SlotNone:
			return &InputError{Message: "穿在身上的裝備不能賣，請先卸下"}
		case e.Locked:
			return errLocked(s.content.Items[e.ItemID].Name)
		case s.content.Items[e.ItemID].SellPrice <= 0:
			return &InputError{Message: "商店不收購這件裝備"}
		}
		c.Coins += e.worn(s.content.Items[e.ItemID].SellPrice)
		c.Equipment = slices.Delete(c.Equipment, i, i+1)
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("賣出裝備: %w", err)
	}
	return s.sheet(c)
}

func checkTrade(requestID string, quantity int) error {
	switch {
	case !requestIDPattern.MatchString(requestID):
		return &InputError{Message: "請求編號需為 8～64 個英文字母、數字或連字號"}
	case quantity < 1 || quantity > maxTrade:
		return &InputError{Message: fmt.Sprintf("數量需為 1～%d", maxTrade)}
	}
	return nil
}
