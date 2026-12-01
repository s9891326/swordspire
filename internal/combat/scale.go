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
	f.MaxHP = int(math.Round(float64(f.MaxHP) * (1 + extra*r.HPPerMember)))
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
