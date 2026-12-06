package content

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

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
	// Description 是道具的一句話描述，供背包提示顯示。
	Description string
	Kind        ItemKind
	// Price 是商店的販售價（玩家買入），0 代表商店不販售；SellPrice 是商店的收購價，0 代表不收購。
	Price     int
	SellPrice int
	// Rarity 是稀有度，省略時為普通。
	Rarity Rarity
	// Consumable 只用於消耗品，Equipment 只用於裝備。
	Consumable *Consumable
	Equipment  *Equipment
}

// Describe 回傳道具的屬性說明：裝備的基礎數值與特效、消耗品的效果；素材沒有說明。
func (i Item) Describe() []string {
	var out []string
	if c := i.Consumable; c != nil {
		switch c.Effect {
		case EffectHeal:
			out = append(out, fmt.Sprintf("回復 HP %s%%", percent(c.Ratio)))
		case EffectRevive:
			out = append(out, fmt.Sprintf("救起倒地的隊友，回復 HP %s%%", percent(c.Ratio)))
		}
		if len(c.Cures) > 0 {
			names := make([]string, len(c.Cures))
			for n, s := range c.Cures {
				names[n] = s.Name()
			}
			out = append(out, "解除"+strings.Join(names, "、"))
		}
	}
	if e := i.Equipment; e != nil {
		for _, v := range []struct {
			name  string
			value int
		}{{"攻擊", e.Attack}, {"防禦力", e.Defense}, {"力量", e.Strength}, {"敏捷", e.Agility}} {
			if v.value != 0 {
				out = append(out, fmt.Sprintf("%s %+d", v.name, v.value))
			}
		}
		out = append(out, e.Effects.Describe()...)
	}
	return out
}

// Rarity 是道具的稀有度，由低到高。
type Rarity string

// 稀有度。
const (
	RarityCommon    Rarity = "common"    // 普通
	RarityFine      Rarity = "fine"      // 精良
	RarityRare      Rarity = "rare"      // 稀有
	RarityEpic      Rarity = "epic"      // 史詩
	RarityLegendary Rarity = "legendary" // 傳說
)

var rarities = []Rarity{RarityCommon, RarityFine, RarityRare, RarityEpic, RarityLegendary}

// Effect 是消耗品的效果。
type Effect string

// 消耗品效果。
const (
	EffectHeal   Effect = "heal"   // 回復自己的 HP
	EffectRevive Effect = "revive" // 救起倒地的隊友
	EffectCure   Effect = "cure"   // 解除自己或隊友的狀態異常
)

var effects = []Effect{EffectHeal, EffectRevive, EffectCure}

// Consumable 是消耗品的使用數值。時間單位是 tick。
type Consumable struct {
	Effect Effect
	// Ratio 是回復或起身的 HP 佔最大 HP 的比例；解除狀態的道具沒有這個數值。
	Ratio float64
	// Cures 是生效時解除的狀態異常；回復道具可省略。
	Cures    []Status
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
	WeaponID string
	Attack   int
	Defense  int
	Strength int
	Agility  int
	// Durability 是主手武器的耐久上限（CRF-10）；其他部位沒有耐久，為 0。
	Durability int
	// Effects 是飾品特效，只有飾品可以設定。
	Effects Effects
}

// Effects 是飾品特效的數值；沒有設定的特效為零值。多件飾品的特效以 Add 合併。
type Effects struct {
	// DodgeChance 加在自動戰鬥的迴避機率上，0 到 1。
	DodgeChance float64
	// SPRegen 是每 10 tick 額外回復的 SP。
	SPRegen int
	// ParryAttack 是招架成功後攻擊力提升的比例，持續 ParryDuration tick。
	ParryAttack   float64
	ParryDuration int
}

// Describe 回傳每種已設定的特效說明，供角色頁顯示。
func (e Effects) Describe() []string {
	var out []string
	if e.DodgeChance > 0 {
		out = append(out, fmt.Sprintf("自動迴避率 +%s%%", percent(e.DodgeChance)))
	}
	if e.SPRegen > 0 {
		out = append(out, fmt.Sprintf("SP 回復 +%d／秒", e.SPRegen))
	}
	if e.ParryAttack > 0 {
		out = append(out, fmt.Sprintf("招架後 %.1f 秒內攻擊 +%s%%", float64(e.ParryDuration)/10, percent(e.ParryAttack)))
	}
	return out
}

func percent(v float64) string { return strconv.FormatFloat(v*100, 'f', -1, 64) }

// Add 回傳合併 o 之後的特效：機率、回復量與提升比例相加，持續時間取較長者。
func (e Effects) Add(o Effects) Effects {
	return Effects{
		DodgeChance:   e.DodgeChance + o.DodgeChance,
		SPRegen:       e.SPRegen + o.SPRegen,
		ParryAttack:   e.ParryAttack + o.ParryAttack,
		ParryDuration: max(e.ParryDuration, o.ParryDuration),
	}
}

// ItemStack 是一種道具與數量。
type ItemStack struct {
	ItemID   string
	Quantity int
}

func parseItem(o *object, id string) Item {
	item := Item{ID: id, Name: o.str("name"), Description: o.str("description"), Kind: ItemKind(o.str("kind")),
		Price: o.optionalInteger("price", 0), SellPrice: o.optionalInteger("sell_price", 0)}
	item.Rarity = parseRarity(o)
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

// parseRarity 讀取稀有度；省略時為普通。
func parseRarity(o *object) Rarity {
	if _, ok := o.fields["rarity"]; !ok {
		return RarityCommon
	}
	r := Rarity(o.str("rarity"))
	if r != "" && !slices.Contains(rarities, r) {
		names := make([]string, len(rarities))
		for i, v := range rarities {
			names[i] = string(v)
		}
		o.failField("rarity", "未知的稀有度 %q（可用 %s）", r, strings.Join(names, "、"))
		return RarityCommon
	}
	return r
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
	if c.Effect == EffectHeal || c.Effect == EffectCure {
		c.Cures = o.statusList("cures")
	}
	if c.Effect == EffectCure && len(c.Cures) == 0 {
		o.failField("cures", "至少需要一種狀態異常")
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
	if e.Slot == SlotMainHand {
		e.Durability = o.integer("durability", 1)
	} else if _, ok := o.fields["durability"]; ok {
		o.failField("durability", "只有主手武器有耐久")
	}
	if fx := o.optionalObject("effects"); fx != nil {
		if e.Slot != SlotAccessory {
			o.failField("effects", "只有飾品可以設定特效")
		}
		e.Effects = parseEffects(fx)
	}
	return e
}

// parseEffects 讀取飾品特效；至少要設定一種。
func parseEffects(o *object) Effects {
	defer o.done()
	var fx Effects
	if _, ok := o.fields["dodge_chance"]; ok {
		fx.DodgeChance = o.chance("dodge_chance")
	}
	fx.SPRegen = o.optionalInteger("sp_regen", 1)
	if p := o.optionalObject("parry_attack"); p != nil {
		fx.ParryAttack = p.positive("ratio")
		fx.ParryDuration = p.integer("duration", 1)
		p.done()
	}
	if len(o.keys) == 0 {
		o.child("effects", o.node).fail("至少要設定一種特效")
	}
	return fx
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

// parseStacks 讀取欄位 key 的素材與消耗品清單。
func parseStacks(o *object, key string, c *Content) []ItemStack {
	var out []ItemStack
	for _, e := range o.list(key) {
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
