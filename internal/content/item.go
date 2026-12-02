package content

import "slices"

// ItemKind 是道具分類。
type ItemKind string

// 道具分類。
const (
	KindMaterial   ItemKind = "material"   // 素材：可堆疊
	KindConsumable ItemKind = "consumable" // 消耗品：可堆疊，戰鬥中自動使用
	KindEquipment  ItemKind = "equipment"  // 裝備：每件是獨立實例
)

// Item 是一種道具。
type Item struct {
	ID   string
	Name string
	Kind ItemKind
	// Price 是商店的販售價（玩家買入），0 代表商店不販售；SellPrice 是商店的收購價，0 代表不收購。
	Price     int
	SellPrice int
	// Consumable 只用於消耗品，Equipment 只用於裝備。
	Consumable *Consumable
	Equipment  *Equipment
}

// Effect 是消耗品的效果。
type Effect string

// 消耗品效果。
const (
	EffectHeal       Effect = "heal"        // 回復自己的 HP
	EffectRevive     Effect = "revive"      // 救起倒地的隊友
	EffectCurePoison Effect = "cure_poison" // 解毒；中毒狀態實作前戰鬥中不使用
)

var effects = []Effect{EffectHeal, EffectRevive, EffectCurePoison}

// Consumable 是消耗品的使用數值。時間單位是 tick。
type Consumable struct {
	Effect Effect
	// Ratio 是回復或起身的 HP 佔最大 HP 的比例；解毒藥沒有這個數值。
	Ratio    float64
	Windup   int // 下指令到生效
	Recovery int // 生效後的硬直
	Cooldown int // 自下指令起算
}

// EquipSlot 是裝備的部位。
type EquipSlot string

// 裝備部位。飾品可放在任一個飾品欄。
const (
	SlotMainHand  EquipSlot = "main_hand"
	SlotOffHand   EquipSlot = "off_hand"
	SlotBody      EquipSlot = "body"
	SlotAccessory EquipSlot = "accessory"
)

var equipSlots = []EquipSlot{SlotMainHand, SlotOffHand, SlotBody, SlotAccessory}

// Equipment 是裝備的基礎數值。
type Equipment struct {
	Slot EquipSlot
	// WeaponID 只用於主手與副手：主手裝備決定角色使用的武器，副手只能搭配這種武器。
	WeaponID   string
	Attack     int
	Defense    int
	Strength   int
	Agility    int
	Durability int // 耐久上限
}

// ItemStack 是一種道具與數量。
type ItemStack struct {
	ItemID   string
	Quantity int
}

func parseItem(o *object, id string) Item {
	item := Item{ID: id, Name: o.str("name"), Kind: ItemKind(o.str("kind")),
		Price: o.optionalInteger("price", 0), SellPrice: o.optionalInteger("sell_price", 0)}
	if item.Price > 0 && item.SellPrice > item.Price {
		o.failField("sell_price", "收購價 %d 不可高於販售價 %d", item.SellPrice, item.Price)
	}
	switch item.Kind {
	case KindMaterial, "": // 空值的錯誤已回報
	case KindConsumable:
		item.Consumable = parseConsumable(o, "consumable")
	case KindEquipment:
		item.Equipment = parseEquipment(o, "equipment")
	default:
		o.failField("kind", "未知的分類 %q（可用 %s、%s、%s）", item.Kind, KindMaterial, KindConsumable, KindEquipment)
	}
	return item
}

func parseConsumable(parent *object, key string) *Consumable {
	o := parent.object(key)
	if o == nil {
		return nil
	}
	defer o.done()
	c := &Consumable{Effect: Effect(o.str("effect"))}
	if c.Effect != "" && !slices.Contains(effects, c.Effect) {
		o.failField("effect", "未知的效果 %q", c.Effect)
	}
	if c.Effect == EffectHeal || c.Effect == EffectRevive {
		c.Ratio = o.chance("ratio")
	}
	c.Windup = o.integer("windup", 1)
	c.Recovery = o.integer("recovery", 0)
	c.Cooldown = o.integer("cooldown", 0)
	return c
}

func parseEquipment(parent *object, key string) *Equipment {
	o := parent.object(key)
	if o == nil {
		return nil
	}
	defer o.done()
	e := &Equipment{Slot: EquipSlot(o.str("slot"))}
	if e.Slot != "" && !slices.Contains(equipSlots, e.Slot) {
		o.failField("slot", "未知的部位 %q", e.Slot)
	}
	if e.Slot == SlotMainHand || e.Slot == SlotOffHand {
		e.WeaponID = o.id("weapon")
	}
	e.Attack = o.integer("attack", 0)
	e.Defense = o.integer("defense", 0)
	e.Strength = o.integer("strength", 0)
	e.Agility = o.integer("agility", 0)
	e.Durability = o.integer("durability", 1)
	return e
}

// parseStarterEquipment 讀取武器的起始裝備：部位不重複、手持裝備需屬於這把武器，且一定要有主手。
func parseStarterEquipment(o *object, weaponID string, c *Content) []string {
	const key = "starter_equipment"
	elements := o.list(key)
	if elements == nil {
		return nil
	}
	var out []string
	used := map[EquipSlot]bool{}
	for _, e := range elements {
		id := e.str()
		if id == "" {
			continue
		}
		def := c.Items[id].Equipment
		switch {
		case def == nil:
			e.fail("找不到裝備 %q", id)
		case used[def.Slot]:
			e.fail("部位 %q 重複", def.Slot)
		case def.WeaponID != "" && def.WeaponID != weaponID:
			e.fail("裝備 %q 屬於其他武器", id)
		default:
			used[def.Slot] = true
			out = append(out, id)
		}
	}
	if !used[SlotMainHand] {
		o.failField(key, "缺少主手裝備")
	}
	return out
}

// parseStarterItems 讀取建立角色時持有的素材與消耗品。
func parseStarterItems(o *object, c *Content) []ItemStack {
	var out []ItemStack
	for _, e := range o.list("starter_items") {
		s := e.object()
		if s == nil {
			continue
		}
		stack := ItemStack{ItemID: s.str("item"), Quantity: s.integer("quantity", 1)}
		def, ok := c.Items[stack.ItemID]
		switch {
		case stack.ItemID == "":
		case !ok || def.Kind == KindEquipment:
			s.failField("item", "找不到素材或消耗品 %q", stack.ItemID)
		case slices.ContainsFunc(out, func(prev ItemStack) bool { return prev.ItemID == stack.ItemID }):
			s.failField("item", "重複的道具 %q", stack.ItemID)
		}
		out = append(out, stack)
		s.done()
	}
	return out
}
