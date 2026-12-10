package account

import (
	"context"
	"fmt"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// Slot 是角色身上的裝備欄；空字串代表放在背包。
type Slot string

// 裝備欄。
const (
	SlotNone       Slot = ""
	SlotMainHand   Slot = "main_hand"
	SlotOffHand    Slot = "off_hand"
	SlotBody       Slot = "body"
	SlotAccessory1 Slot = "accessory_1"
	SlotAccessory2 Slot = "accessory_2"
)

// Slots 依顯示順序列出所有裝備欄。
var Slots = []Slot{SlotMainHand, SlotOffHand, SlotBody, SlotAccessory1, SlotAccessory2}

// kind 回傳能放進這個欄位的裝備部位。
func (s Slot) kind() content.EquipSlot {
	if s == SlotAccessory1 || s == SlotAccessory2 {
		return content.SlotAccessory
	}
	return content.EquipSlot(s)
}

// Equipment 是角色持有的一件裝備，各自保存屬性與強化。
type Equipment struct {
	ID       int64 // 保存時給定；0 代表尚未保存
	ItemID   string
	Slot     Slot
	Attack   int
	Defense  int
	Strength int
	Agility  int
	// Durability 與 MaxDurability 只用於主手武器（CRF-10）：出手消耗，歸零就碎裂消失；其他裝備為 0。
	Durability    int
	MaxDurability int
	Quality       int // 品質百分比；製作防具與飾品時隨機，其他來源為 100
	Enhance       int // 強化等級
	// EnhanceSteps 依序記錄每一級選的強化方向，長度等於 Enhance；失敗時從尾端還原。
	EnhanceSteps []string
	// Name 是命名鑄劍的自訂名稱；其他裝備為空字串。
	Name string
	// 以下是命名鑄劍時由名字與日期決定的百分比；沒有自訂名稱時為 0。
	AttackPct   int
	StrengthPct int
	AgilityPct  int
	// Maker 是製作或鑄造者當時的角色名稱（CRF-07）；不是製作出來的裝備為空字串。
	Maker string
	// Locked 表示已鎖定：不能賣出或分解。
	Locked bool
	// ForgeRequest 是鑄造這把武器的請求編號，重送時用來回傳第一次的結果。
	ForgeRequest string
}

// newEquipment 依道具定義建立一件放在背包的標準品質（100%）裝備。
func newEquipment(itemID string, def content.Equipment) Equipment {
	return newEquipmentAt(itemID, def, 100)
}

// newEquipmentAt 依道具定義與品質百分比建立一件放在背包的裝備。
func newEquipmentAt(itemID string, def content.Equipment, quality int) Equipment {
	return Equipment{
		Durability: def.Durability, MaxDurability: def.Durability,
		ItemID: itemID, Quality: quality,
		Attack:  content.ScaleStat(def.Attack, quality),
		Defense: content.ScaleStat(def.Defense, quality), Strength: content.ScaleStat(def.Strength, quality),
		Agility: content.ScaleStat(def.Agility, quality),
	}
}

// starter 回傳以 w 建立角色時穿上的裝備。
func (s *Characters) starter(w content.Weapon) []Equipment {
	var out []Equipment
	for _, id := range w.StarterEquipment {
		def := *s.content.Items[id].Equipment
		e := newEquipment(id, def)
		e.Slot = Slot(def.Slot)
		if def.Slot == content.SlotAccessory {
			e.Slot = SlotAccessory1
		}
		out = append(out, e)
	}
	return out
}

// Equip 把裝備放進指定欄位，原本在該欄位的裝備退回背包；slot 為 SlotNone 時卸下。
//
// 主手裝備決定角色使用的武器：主手不能卸下，換成另一種武器時不相容的副手一併退回背包。
// 已開始的戰鬥不受影響。
func (s *Characters) Equip(ctx context.Context, accountID, equipmentID int64, slot Slot) (Sheet, error) {
	if slot != SlotNone && !slices.Contains(Slots, slot) {
		return Sheet{}, &InputError{Message: "沒有這個裝備欄"}
	}
	c, err := s.store.UpdateCharacter(ctx, accountID, func(c *Character) error {
		return s.equip(c, equipmentID, slot)
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("更換裝備: %w", err)
	}
	return s.sheet(c)
}

func (s *Characters) equip(c *Character, equipmentID int64, slot Slot) error {
	i := slices.IndexFunc(c.Equipment, func(e Equipment) bool { return e.ID == equipmentID })
	if i < 0 {
		return &InputError{Message: "沒有這件裝備"}
	}
	if slot == SlotNone {
		if c.Equipment[i].Slot == SlotMainHand {
			return &InputError{Message: "主手不能空著，請直接換上另一把武器"}
		}
		c.Equipment[i].Slot = SlotNone
		return nil
	}
	def := s.content.Items[c.Equipment[i].ItemID].Equipment
	switch {
	case def == nil || def.Slot != slot.kind():
		return &InputError{Message: "這件裝備不能放在這個欄位"}
	case slot == SlotOffHand && def.WeaponID != c.WeaponID:
		return &InputError{Message: "這件副手裝備不能搭配目前的武器"}
	}
	s.place(c, i, slot, def)
	return nil
}

// place 把 c.Equipment[i] 放進 slot（已驗證可放），原本在該欄位的裝備退回背包；
// 放進主手時一併換成該武器，並退回不相容的副手。
func (s *Characters) place(c *Character, i int, slot Slot, def *content.Equipment) {
	for j := range c.Equipment {
		if c.Equipment[j].Slot == slot {
			c.Equipment[j].Slot = SlotNone
		}
	}
	c.Equipment[i].Slot = slot
	if slot != SlotMainHand {
		return
	}
	c.WeaponID = def.WeaponID
	for j, e := range c.Equipment {
		if e.Slot != SlotOffHand {
			continue
		}
		if off := s.content.Items[e.ItemID].Equipment; off == nil || off.WeaponID != c.WeaponID {
			c.Equipment[j].Slot = SlotNone
		}
	}
}
