package account

import (
	"fmt"
	"math"
	"strconv"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// attributeHelpBody 是各能力值的實際效果說明（CHR-08），數值來自 content/ 的設定。
type attributeHelpBody struct {
	Strength string `json:"strength"`
	Agility  string `json:"agility"`
	Vitality string `json:"vitality"`
	Spirit   string `json:"spirit"`
	Luck     string `json:"luck"`
}

func attributeHelp(r content.CombatRules) attributeHelpBody {
	a := r.Attributes
	vitality := fmt.Sprintf("每 1 點：最大 HP +%d", a.VitalityHP)
	if a.VitalityPerDefense > 0 {
		vitality += fmt.Sprintf("；每滿 %d 點防禦力 +1", a.VitalityPerDefense)
	}
	return attributeHelpBody{
		Strength: fmt.Sprintf("每 1 點：傷害公式的攻擊力 +%d。超過 %d 的部分，每點對部位的傷害 +%s%%（無上限）、招架成功後的破綻 +%s 秒（最多 +%s 秒）。",
			combat.StrengthWeight, a.StrengthBaseline, percentText(a.PartPerStrength),
			secondsText(a.BreakPerStrength), secondsText(float64(a.BreakCap))),
		Agility: fmt.Sprintf("每 1 點：自動招架與迴避機率 +%s%%（各自最高 %s%%）。超過 %d 的部分，每點攻擊前搖與硬直 −%s%%（最多 %s%%）、暴擊率 +%s%%（最多 +%s%%）。",
			percentText(r.Auto.AgilityChance), percentText(r.Auto.ReactionCap), a.AgilityBaseline,
			percentText(a.SpeedPerAgility), percentText(a.SpeedCap),
			percentText(a.CriticalPerAgility), percentText(a.CriticalCap)),
		Vitality: vitality + "。從 0 起算，沒有上限。",
		Spirit: fmt.Sprintf("每 1 點：最大 SP +%d（無上限）、SP 回復量 +%s%%（最多 +%s%%）。從 0 起算。",
			a.SpiritSP, percentText(a.SpiritRegen), percentText(a.SpiritRegenCap)),
		Luck: fmt.Sprintf("每 1 點：暴擊率 +%s%%（最多 +%s%%）、自己的掉落機率倍率 +%s%%（倍率最多 %s，掉落機率上限 100%%）。從 0 起算。",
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
