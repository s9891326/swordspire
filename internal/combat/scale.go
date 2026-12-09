package combat

import (
	"math"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// ScaleForParty 依隊伍人數回傳縮放後的怪物，不修改 f。超過 1 人的每位成員讓 HP 增加
// HPPerMember、招式硬直與冷卻縮短 HastePerMember；前搖不變，預兆的反應時間與單人相同。
func ScaleForParty(f Fighter, r content.PartyScaling, members int) Fighter {
	extra := float64(max(0, members-1))
	grow := func(hp int) int { return int(math.Round(float64(hp) * (1 + extra*r.HPPerMember))) }
	f.MaxHP = grow(f.MaxHP)
	f.Parts = slices.Clone(f.Parts)
	for i := range f.Parts {
		f.Parts[i].MaxHP = grow(f.Parts[i].MaxHP)
	}
	if len(f.Summons) > 0 {
		summons := make(map[string]Fighter, len(f.Summons))
		for id, tpl := range f.Summons {
			summons[id] = ScaleForParty(tpl, r, members)
		}
		f.Summons = summons
	}

	shorten := func(t Tick) Tick {
		return Tick(math.Round(float64(t) * max(0, 1-extra*r.HastePerMember)))
	}
	f.Skills = slices.Clone(f.Skills)
	for i := range f.Skills {
		f.Skills[i].Attack.Recovery = shorten(f.Skills[i].Attack.Recovery)
		f.Skills[i].Cooldown = shorten(f.Skills[i].Cooldown)
	}
	return f
}

// ScaleStats 回傳 HP（含部位耐久）乘上 hp、攻擊乘上 attack 的怪物，召喚的小怪一併縮放，
// 不修改 f。HP 與部位耐久至少是 1。
func ScaleStats(f Fighter, hp, attack float64) Fighter {
	grow := func(v int, m float64) int { return int(math.Round(float64(v) * m)) }
	f.MaxHP, f.Attack = max(1, grow(f.MaxHP, hp)), grow(f.Attack, attack)
	f.Parts = slices.Clone(f.Parts)
	for i := range f.Parts {
		f.Parts[i].MaxHP = max(1, grow(f.Parts[i].MaxHP, hp))
	}
	if len(f.Summons) > 0 {
		summons := make(map[string]Fighter, len(f.Summons))
		for id, tpl := range f.Summons {
			summons[id] = ScaleStats(tpl, hp, attack)
		}
		f.Summons = summons
	}
	return f
}

// SoloFactors 回傳 members 人的隊伍打這隻怪物時 HP 與攻擊要乘上的單人倍率：
// HP 倍率固定是資料檔的值（人數越多的 HP 成長由 ScaleForParty 負責，組隊才不會比單人吃虧）；
// 攻擊倍率 1 人是資料檔的值，隨人數線性回到 FullParty 人以上的 1。solo 為 nil 時都是 1。
func SoloFactors(solo *content.Solo, r content.PartyScaling, members int) (hp, attack float64) {
	if solo == nil {
		return 1, 1
	}
	filled := min(1, float64(max(0, members-1))/float64(max(1, r.FullParty-1)))
	ease := func(v float64) float64 { return v + float64((1-v)*filled) }
	return solo.HP, ease(solo.Attack)
}
