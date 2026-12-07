package account

import (
	"fmt"
	"math"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// derivedBody 是由能力值與武器換算出的戰鬥數值，供角色頁顯示。
type derivedBody struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Cap   string `json:"cap"` // 上限；沒有上限寫「無上限」
	Note  string `json:"note"`
}

// derivedStats 依目前能力值與出戰武器，算出暴擊率、功速、招架、迴避等數值。
// 防禦機率是攻擊模式下的值，不含飾品加成。
func derivedStats(r content.CombatRules, w content.Weapon, strength, agility, spirit, luck int) []derivedBody {
	a := r.Attributes
	quick := float64(max(0, agility-a.AgilityBaseline))
	agiCrit := min(a.CriticalCap, quick*a.CriticalPerAgility)
	luckCrit := min(a.LuckCriticalCap, float64(max(0, luck))*a.CriticalPerLuck)
	crit := min(1, r.Damage.CriticalChance+agiCrit+luckCrit)
	speed := min(a.SpeedCap, quick*a.SpeedPerAgility)

	out := []derivedBody{
		{"暴擊率", percentText(crit) + "%", percentText(min(1, r.Damage.CriticalChance+a.CriticalCap+a.LuckCriticalCap)) + "%",
			fmt.Sprintf("基礎 %s%%，敏捷 +%s%%，幸運 +%s%%。暴擊時傷害 ×%s。",
				percentText(r.Damage.CriticalChance), percentText(agiCrit), percentText(luckCrit), numberText(r.Damage.CriticalMultiplier))},
		{"功速", "-" + percentText(speed) + "%", "-" + percentText(a.SpeedCap) + "%",
			fmt.Sprintf("出招前搖與硬直縮短的比例，敏捷超過 %d 點後才有，越高出手越快。", a.AgilityBaseline)},
	}
	reaction := func(base float64) float64 {
		return min(r.Auto.ReactionCap, base+float64(agility)*r.Auto.AgilityChance)
	}
	defend := func(name string, base, bonus float64, agile bool, note string) {
		if base == 0 {
			return
		}
		chance := min(1, base)
		if agile {
			chance = reaction(base)
		}
		limit := r.Auto.ReactionCap
		if !agile {
			limit = 1
		}
		out = append(out, derivedBody{name, percentText(chance) + "%", percentText(limit) + "%",
			fmt.Sprintf("%s防禦模式再 +%s%%。", note, percentText(bonus))})
	}
	d := w.DefenseChance
	defend("招架率", d.Parry, r.Auto.DefendParryBonus, true, "被攻擊時自動招架的機率，成功可化解傷害並反擊。")
	defend("閃避率", d.Dodge, r.Auto.DefendDodgeBonus, true, "被攻擊時自動閃開的機率，不含飾品加成。")
	defend("格擋率", d.Block, r.Auto.DefendBlockBonus, false, "被攻擊時自動格擋、減少傷害的機率，不受敏捷影響。")

	might := float64(max(0, strength-a.StrengthBaseline))
	breakTicks := min(float64(a.BreakCap), math.Floor(might*a.BreakPerStrength))
	regen := min(a.SpiritRegenCap, float64(max(0, spirit))*a.SpiritRegen)
	out = append(out,
		derivedBody{"部位傷害", "+" + percentText(might*a.PartPerStrength) + "%", "無上限",
			fmt.Sprintf("力量超過 %d 點後，攻擊敵人弱點部位的額外傷害。", a.StrengthBaseline)},
		derivedBody{"招架破綻", fmt.Sprintf("+%s 秒", secondsText(breakTicks)), fmt.Sprintf("+%s 秒", secondsText(float64(a.BreakCap))), "招架成功後敵人多露出的破綻時間，由力量決定。"},
		derivedBody{"SP 回復", "+" + percentText(regen) + "%", "+" + percentText(a.SpiritRegenCap) + "%", "SP 自然回復的速度加成，由精神決定。"},
		derivedBody{"掉落倍率", "×" + numberText(combat.DropMultiplier(a, luck)), "×" + numberText(a.DropMultiplierCap), "自己的掉落機率倍率，由幸運決定。"},
	)
	return out
}
