package content

import "math"

// UpkeepRules 是裝備的修理、分解與全滅損耗（CRF-05、06）。
type UpkeepRules struct {
	// RepairCoinsPerPoint 是修理每點耐久的晶幣；0 代表不能修理。
	RepairCoinsPerPoint float64
	// RepairEnhanceSurcharge 是裝備每強化一級，修理費增加的比例。
	RepairEnhanceSurcharge float64
	// WipeLossRatio 是全滅時身上每件裝備額外損失的耐久（佔耐久上限的比例）。
	WipeLossRatio float64
	// SalvageRatio 是分解時拆回配方素材的比例，每種素材無條件捨去；0 代表不能分解。
	SalvageRatio float64
}

// RepairCost 是把缺少 missing 點耐久、強化 +enhance 的裝備修好的晶幣，無條件進位；沒有缺少時為 0。
func (u UpkeepRules) RepairCost(missing, enhance int) int {
	if missing <= 0 {
		return 0
	}
	return int(math.Ceil(float64(missing) * u.RepairCoinsPerPoint * (1 + u.RepairEnhanceSurcharge*float64(enhance))))
}

// WipeLoss 是全滅時耐久上限為 maxDurability 的裝備額外損失的耐久，至少 1 點（比例為 0 時不損失）。
func (u UpkeepRules) WipeLoss(maxDurability int) int {
	if u.WipeLossRatio <= 0 || maxDurability <= 0 {
		return 0
	}
	return max(1, int(math.Ceil(float64(maxDurability)*u.WipeLossRatio)))
}

// Salvage 回傳分解 r 的產物能拆回的素材；每種素材捨去後為 0 的略過。
func (u UpkeepRules) Salvage(r Recipe) []ItemStack {
	var out []ItemStack
	for _, m := range r.Materials {
		if n := int(float64(m.Quantity) * u.SalvageRatio); n > 0 {
			out = append(out, ItemStack{ItemID: m.ItemID, Quantity: n})
		}
	}
	return out
}

func parseUpkeep(parent *object) UpkeepRules {
	o := parent.optionalObject("upkeep")
	if o == nil {
		return UpkeepRules{}
	}
	defer o.done()
	var u UpkeepRules
	u.RepairCoinsPerPoint = o.positive("repair_coins_per_point")
	if _, ok := o.fields["repair_enhance_surcharge"]; ok {
		u.RepairEnhanceSurcharge = o.number("repair_enhance_surcharge")
	}
	u.WipeLossRatio = o.ratio("wipe_loss_ratio")
	u.SalvageRatio = o.chance("salvage_ratio")
	return u
}
