package content

import (
	"fmt"
	"slices"
)

// Recipe 是一條製作配方：消耗素材與晶幣，產出一種道具。
type Recipe struct {
	ID string
	// ItemID 是產物；Quantity 是一次製作的產出數量（裝備固定 1）。
	ItemID   string
	Quantity int
	Coins    int
	// Materials 是消耗的素材，不含重複的道具。
	Materials []ItemStack
	// Quality 是裝備成品的品質範圍；藥水、素材與命名鑄造的武器沒有品質，為 nil。
	Quality *QualityRange
	// Named 表示產物是主手武器：製作時要取名，能力值由名字、日期與隨機共同決定。
	Named bool
}

// QualityRange 是品質的範圍，單位是百分比：成品的各項屬性 = 基礎數值 × 品質 ÷ 100，四捨五入。
type QualityRange struct {
	Min int
	Max int
}

// ForgingRules 是鍛造熟練度與命名鑄劍的數值。
type ForgingRules struct {
	// Gain 是每製作一件裝備增加的熟練度。
	Gain int
	// PointsPerStep 是每提高 1 個百分點的品質下限需要的熟練度；0 代表熟練度不影響品質。
	PointsPerStep int
	Naming        NamingRules
}

// NamingRules 是命名鑄劍的數值。
type NamingRules struct {
	// MaxLength 是名字最多的字數。
	MaxLength int
	// Percent 是攻擊、力量、敏捷各自抽出的百分比範圍。
	Percent QualityRange
	// NameWeight（0～100）是名字與日期決定的部分佔最終百分比的比重，其餘由每次鑄造的隨機決定。
	// 100 表示完全由名字決定（同一天同名永遠相同），0 表示完全隨機。
	NameWeight int
}

// defaultNaming 是內容沒有設定命名規則時使用的值。
var defaultNaming = NamingRules{MaxLength: 12, Percent: QualityRange{Min: 60, Max: 150}, NameWeight: 50}

// Floor 回傳鍛造熟練度 points 時配方的品質下限：配方下限加上熟練度換算的百分點，最高到配方上限。
func (r ForgingRules) Floor(q QualityRange, points int) int {
	if r.PointsPerStep <= 0 {
		return q.Min
	}
	return min(q.Max, q.Min+points/r.PointsPerStep)
}

// ScaleStat 依品質百分比換算一項屬性，四捨五入；屬性為 0 時維持 0。
func ScaleStat(base, quality int) int {
	return (base*quality + 50) / 100
}

func parseRecipe(o *object, id string, c *Content) Recipe {
	r := Recipe{ID: id, Quantity: 1}
	r.ItemID = o.str("item")
	item, known := c.Items[r.ItemID]
	if r.ItemID != "" && !known {
		o.failField("item", "找不到道具 %q", r.ItemID)
	}
	r.Coins = o.integer("coins", 0)
	r.Materials = parseMaterials(o, c)
	quality := o.optionalObject("quality")
	switch {
	case !known:
	case item.Kind == KindEquipment:
		if _, ok := o.fields["quantity"]; ok {
			o.failField("quantity", "裝備一次只製作一件，不可設定數量")
		}
		r.Named = item.Equipment != nil && item.Equipment.Slot == SlotMainHand
		switch {
		case r.Named && quality != nil:
			o.failField("quality", "武器由名字決定能力值，不可設定品質")
			quality = nil
		case !r.Named && quality == nil:
			o.child("quality", o.node).fail("製作裝備需要設定品質範圍")
		}
	default:
		r.Quantity = o.optionalInteger("quantity", 1)
		if r.Quantity == 0 {
			r.Quantity = 1
		}
		if quality != nil {
			o.failField("quality", "只有裝備有品質")
			quality = nil
		}
	}
	if quality != nil {
		r.Quality = parseQuality(quality)
	}
	return r
}

func parseMaterials(o *object, c *Content) []ItemStack {
	elements := o.list("materials")
	if elements != nil && len(elements) == 0 {
		o.failField("materials", "至少需要一種素材")
	}
	var out []ItemStack
	for _, e := range elements {
		s := e.object()
		if s == nil {
			continue
		}
		stack := ItemStack{ItemID: s.str("item"), Quantity: s.integer("quantity", 1)}
		def, ok := c.Items[stack.ItemID]
		switch {
		case stack.ItemID == "":
		case !ok || def.Kind != KindMaterial:
			s.failField("item", "找不到素材 %q", stack.ItemID)
		case slices.ContainsFunc(out, func(prev ItemStack) bool { return prev.ItemID == stack.ItemID }):
			s.failField("item", "重複的素材 %q", stack.ItemID)
		}
		out = append(out, stack)
		s.done()
	}
	return out
}

func parseQuality(o *object) *QualityRange {
	defer o.done()
	q := &QualityRange{Min: o.integer("min", 1), Max: o.integer("max", 1)}
	if q.Min > q.Max {
		o.failField("min", "下限 %d 不可高於上限 %d", q.Min, q.Max)
	}
	return q
}

func parseForging(parent *object) ForgingRules {
	o := parent.optionalObject("forging")
	if o == nil {
		return ForgingRules{Naming: defaultNaming}
	}
	defer o.done()
	r := ForgingRules{Gain: o.integer("gain", 0), PointsPerStep: o.integer("points_per_step", 0), Naming: defaultNaming}
	if n := o.optionalObject("naming"); n != nil {
		defer n.done()
		r.Naming.MaxLength = n.integer("max_length", 1)
		if p := n.object("percent"); p != nil {
			r.Naming.Percent = *parseQuality(p)
		}
		if _, ok := n.fields["name_weight"]; ok {
			r.Naming.NameWeight = n.integer("name_weight", 0)
			if r.Naming.NameWeight > 100 {
				n.failField("name_weight", "最多 100")
			}
		}
	}
	return r
}

// String 讓品質範圍在錯誤訊息與日誌裡好讀。
func (q QualityRange) String() string { return fmt.Sprintf("%d%%～%d%%", q.Min, q.Max) }
