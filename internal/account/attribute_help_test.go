package account

import (
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func TestAttributeHelp(t *testing.T) {
	rules := content.CombatRules{
		Auto: content.AutoRules{AgilityChance: 0.005, ReactionCap: 0.75},
		Attributes: content.AttributeRules{
			AgilityBaseline: 10, SpeedPerAgility: 0.005, SpeedCap: 0.3, CriticalPerAgility: 0.003, CriticalCap: 0.3,
			StrengthBaseline: 4, BreakPerStrength: 0.5, BreakCap: 20, PartPerStrength: 0.03,
			VitalityHP: 10, VitalityPerDefense: 4, SpiritSP: 4, SpiritRegen: 0.02, SpiritRegenCap: 0.6,
			CriticalPerLuck: 0.002, LuckCriticalCap: 0.2, DropPerLuck: 0.01, DropMultiplierCap: 1.5,
		},
	}
	got := attributeHelp(rules)
	for _, tt := range []struct {
		name, text string
		want       []string
	}{
		{"力量", got.Strength, []string{"攻擊力 +2", "超過 4", "+3%", "+0.05 秒", "最多 +2 秒"}},
		{"敏捷", got.Agility, []string{"+0.5%（各自最高 75%）", "超過 10", "最多 30%", "+0.3%（最多 +30%）"}},
		{"體力", got.Vitality, []string{"最大 HP +10", "每滿 4 點防禦力 +1", "從 0 起算", "沒有上限"}},
		{"精神", got.Spirit, []string{"最大 SP +4", "+2%（最多 +60%）", "從 0 起算"}},
		{"幸運", got.Luck, []string{"+0.2%（最多 +20%）", "+1%（倍率最多 1.5", "從 0 起算"}},
	} {
		for _, want := range tt.want {
			if !strings.Contains(tt.text, want) {
				t.Errorf("%s說明缺少 %q：%s", tt.name, want, tt.text)
			}
		}
	}
	rules.Attributes.VitalityHP = 25
	if text := attributeHelp(rules).Vitality; !strings.Contains(text, "最大 HP +25") {
		t.Errorf("說明沒有跟隨設定：%s", text)
	}
}
