package account

import (
	"fmt"
	"math"
	"strconv"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// attributeHelpBody 是各能力值每 1 點的效果說明（CHR-08），數值來自 content/ 的設定。
type attributeHelpBody struct {
	Strength string `json:"strength"`
	Agility  string `json:"agility"`
	Vitality string `json:"vitality"`
	Spirit   string `json:"spirit"`
	Luck     string `json:"luck"`
}

func attributeHelp(r content.CombatRules) attributeHelpBody {
	a := r.Attributes
	vitality := fmt.Sprintf("最大 HP +%d", a.VitalityHP)
	if a.VitalityPerDefense > 0 {
		vitality += fmt.Sprintf("；每 %d 點再加防禦力 +1", a.VitalityPerDefense)
	}
	return attributeHelpBody{
		Strength: fmt.Sprintf("攻擊力 +%d。超過 %d 點後，部位傷害每點 +%s%%。",
			combat.StrengthWeight, a.StrengthBaseline, percentText(a.PartPerStrength)),
		Agility: fmt.Sprintf("自動防禦機率 +%s%%（最高 %s%%）。超過 %d 點後，出招與硬直縮短 %s%%（最多 %s%%）、暴擊率 +%s%%（最多 %s%%）。",
			percentText(r.Auto.AgilityChance), percentText(r.Auto.ReactionCap), a.AgilityBaseline,
			percentText(a.SpeedPerAgility), percentText(a.SpeedCap),
			percentText(a.CriticalPerAgility), percentText(a.CriticalCap)),
		Vitality: vitality + "。",
		Spirit: fmt.Sprintf("最大 SP +%d，SP 回復 +%s%%（最多 +%s%%）。",
			a.SpiritSP, percentText(a.SpiritRegen), percentText(a.SpiritRegenCap)),
		Luck: fmt.Sprintf("暴擊率 +%s%%（最多 +%s%%），掉落機率 +%s%%（最多 ×%s）。",
			percentText(a.CriticalPerLuck), percentText(a.LuckCriticalCap),
			percentText(a.DropPerLuck), numberText(a.DropMultiplierCap)),
	}
}

// percentText 把比例寫成百分比數字，去掉浮點誤差。
func percentText(ratio float64) string { return numberText(ratio * 100) }

// secondsText 把 tick（100ms）寫成秒數。
func secondsText(ticks float64) string { return numberText(ticks / 10) }

func numberText(v float64) string {
	return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64)
}
