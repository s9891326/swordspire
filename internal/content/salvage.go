package content

// Salvage 回傳以比例 ratio 分解 r 的產物能拆回的素材；每種素材捨去後為 0 的略過。
func Salvage(r Recipe, ratio float64) []ItemStack {
	var out []ItemStack
	for _, m := range r.Materials {
		if n := int(float64(m.Quantity) * ratio); n > 0 {
			out = append(out, ItemStack{ItemID: m.ItemID, Quantity: n})
		}
	}
	return out
}

// parseSalvageRatio 讀取 salvage_ratio；省略時不能分解。
func parseSalvageRatio(o *object) float64 {
	if _, ok := o.fields["salvage_ratio"]; !ok {
		return 0
	}
	return o.chance("salvage_ratio")
}
