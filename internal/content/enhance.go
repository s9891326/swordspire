package content

import (
	"slices"
)

// EnhanceDirection 是一次強化可選的方向；每成功一級就加上這些屬性。
type EnhanceDirection struct {
	ID   string
	Name string
	// 每級增加的屬性。
	Attack   int
	Defense  int
	Strength int
	Agility  int
	// DurabilityPct 是每級增加的耐久，佔道具基礎耐久上限的百分比（CRF-10）。
	DurabilityPct int
	// SuccessPenalty 是選這個方向時成功率的減少量（0～1）。
	SuccessPenalty float64
}

// EnhanceLevel 是從目前等級強化到下一級的條件。
type EnhanceLevel struct {
	// Success 是基礎成功率（0～1）。
	Success float64
	// Coins 是每次嘗試的晶幣，不論成敗都會扣除。
	Coins int
}

// EnhanceBoost 是提高成功率的輔助素材。
type EnhanceBoost struct {
	ItemID string
	// PerItem 是每個素材增加的成功率；MaxItems 是一次最多可加的數量。
	PerItem  float64
	MaxItems int
}

// EnhanceRules 是武器強化的數值。
type EnhanceRules struct {
	// Levels[i] 是從 +i 強化到 +(i+1) 的條件，長度就是最高等級。
	Levels     []EnhanceLevel
	Boost      EnhanceBoost
	Directions []EnhanceDirection
}

// MaxLevel 是強化的最高等級；沒有設定強化時為 0。
func (r EnhanceRules) MaxLevel() int { return len(r.Levels) }

// Direction 以 ID 找強化方向。
func (r EnhanceRules) Direction(id string) (EnhanceDirection, bool) {
	i := slices.IndexFunc(r.Directions, func(d EnhanceDirection) bool { return d.ID == id })
	if i < 0 {
		return EnhanceDirection{}, false
	}
	return r.Directions[i], true
}

// SuccessRate 回傳從 level 強化、選 direction、加 boosters 個輔助素材時的成功率（0～1）。
func (r EnhanceRules) SuccessRate(level int, d EnhanceDirection, boosters int) float64 {
	if level < 0 || level >= len(r.Levels) {
		return 0
	}
	rate := r.Levels[level].Success + r.Boost.PerItem*float64(min(boosters, r.Boost.MaxItems)) - d.SuccessPenalty
	return min(1, max(0, rate))
}

func parseEnhance(parent *object, c *Content) EnhanceRules {
	o := parent.optionalObject("enhance")
	if o == nil {
		return EnhanceRules{}
	}
	defer o.done()
	var r EnhanceRules
	for _, e := range o.list("levels") {
		l := e.object()
		if l == nil {
			continue
		}
		r.Levels = append(r.Levels, EnhanceLevel{Success: l.chance("success"), Coins: l.integer("coins", 0)})
		l.done()
	}
	if len(r.Levels) == 0 {
		o.failField("levels", "至少需要一級")
	}
	if b := o.object("boost"); b != nil {
		r.Boost = EnhanceBoost{ItemID: b.str("item"), PerItem: b.chance("per_item"), MaxItems: b.integer("max_items", 1)}
		if def, ok := c.Items[r.Boost.ItemID]; r.Boost.ItemID != "" && (!ok || def.Kind != KindMaterial) {
			b.failField("item", "找不到素材 %q", r.Boost.ItemID)
		}
		b.done()
	}
	for _, e := range o.list("directions") {
		d := e.object()
		if d == nil {
			continue
		}
		dir := EnhanceDirection{
			ID: d.id("id"), Name: d.str("name"),
			Attack: d.optionalInteger("attack", 0), Defense: d.optionalInteger("defense", 0),
			Strength: d.optionalInteger("strength", 0), Agility: d.optionalInteger("agility", 0),
		}
		if _, ok := d.fields["success_penalty"]; ok {
			dir.SuccessPenalty = d.ratio("success_penalty")
		}
		dir.DurabilityPct = d.optionalInteger("durability_pct", 1)
		if dir.Attack+dir.Defense+dir.Strength+dir.Agility+dir.DurabilityPct == 0 {
			d.fail("至少要增加一項屬性")
		}
		if slices.ContainsFunc(r.Directions, func(p EnhanceDirection) bool { return p.ID == dir.ID }) {
			d.failField("id", "重複的強化方向 %q", dir.ID)
		}
		r.Directions = append(r.Directions, dir)
		d.done()
	}
	if len(r.Directions) == 0 {
		o.failField("directions", "至少需要一個強化方向")
	}
	return r
}
