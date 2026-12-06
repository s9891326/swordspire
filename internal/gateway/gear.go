package gateway

import (
	"context"
	"errors"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
)

// equipmentName 是裝備的顯示名稱：命名鑄劍用自訂名稱，其他用道具名稱。
func equipmentName(c *content.Content, e account.Equipment) string {
	if e.Name != "" {
		return e.Name
	}
	return c.Items[e.ItemID].Name
}

// heroWeapon 回傳角色主手武器的耐久與它提供的能力值；主手空著或武器沒有耐久時為 nil。
func (g *Gateway) heroWeapon(sheet account.Sheet) *battle.HeroWeapon {
	e := sheet.MainHand
	if e == nil || e.MaxDurability <= 0 {
		return nil
	}
	return &battle.HeroWeapon{
		EquipmentID: e.ID, Name: equipmentName(g.content, *e),
		Durability: e.Durability, MaxDurability: e.MaxDurability,
		Attack: e.Attack, Strength: e.Strength, Agility: e.Agility, Defense: e.Defense,
	}
}

// offHandName 回傳穿在副手的裝備名稱，沒有時為空。
func offHandName(c *content.Content, sheet account.Sheet) string {
	for _, e := range sheet.Equipment {
		if e.Slot == account.SlotOffHand {
			return equipmentName(c, e)
		}
	}
	return ""
}

// spares 列出背包裡可以在整備點換上的主手武器與副手。
func (g *Gateway) spares(sheet account.Sheet) []battle.Spare {
	var out []battle.Spare
	for _, e := range sheet.Equipment {
		def := g.content.Items[e.ItemID].Equipment
		if e.Slot != account.SlotNone || def == nil || (def.Slot != content.SlotMainHand && def.Slot != content.SlotOffHand) {
			continue
		}
		out = append(out, battle.Spare{
			EquipmentID: e.ID, Name: equipmentName(g.content, e), Slot: string(def.Slot),
			Weapon: g.content.Weapons[def.WeaponID].Name, Attack: e.Attack, Defense: e.Defense,
			Durability: e.Durability, MaxDurability: e.MaxDurability,
		})
	}
	return out
}

// equip 是角色在整備點更換裝備時呼叫的函式：換裝後回傳依新裝備算出的角色設定。
func (g *Gateway) equip(accountID int64) func(ctx context.Context, equipmentID int64, slot string) (battle.Hero, error) {
	return func(ctx context.Context, equipmentID int64, slot string) (battle.Hero, error) {
		sheet, err := g.characters.Equip(ctx, accountID, equipmentID, account.Slot(slot))
		var input *account.InputError
		if errors.As(err, &input) {
			return battle.Hero{}, &battle.EquipError{Message: input.Message}
		}
		if err != nil {
			return battle.Hero{}, err
		}
		return g.hero(accountID, sheet), nil
	}
}

// heroWeaponID 是角色出戰的武器種類；主手空著（武器碎裂後）時為空，以拳頭出戰。
func (g *Gateway) heroWeaponID(sheet account.Sheet) string {
	if sheet.Unarmed {
		return ""
	}
	return sheet.WeaponID
}
