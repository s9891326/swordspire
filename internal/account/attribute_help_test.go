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
		{"力量", got.Strength, []string{"攻擊力 +2", "超過 4", "每點 +3%"}},
		{"敏捷", got.Agility, []string{"自動防禦機率 +0.5%（最高 75%）", "超過 10", "縮短 0.5%（最多 30%）", "+0.3%（最多 30%）"}},
		{"體力", got.Vitality, []string{"最大 HP +10", "每 4 點再加防禦力 +1"}},
		{"精神", got.Spirit, []string{"最大 SP +4", "+2%（最多 +60%）"}},
		{"幸運", got.Luck, []string{"+0.2%（最多 +20%）", "+1%（最多 ×1.5）"}},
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

func TestDerivedStats(t *testing.T) {
	rules := content.CombatRules{
		Damage: content.DamageRules{CriticalChance: 0.05, CriticalMultiplier: 1.5},
		Auto:   content.AutoRules{AgilityChance: 0.005, ReactionCap: 0.75},
		Attributes: content.AttributeRules{
			AgilityBaseline: 10, SpeedPerAgility: 0.005, SpeedCap: 0.3, CriticalPerAgility: 0.003, CriticalCap: 0.3,
			StrengthBaseline: 4, PartPerStrength: 0.03, BreakPerStrength: 0.5, BreakCap: 20,
			CriticalPerLuck: 0.002, LuckCriticalCap: 0.2, DropPerLuck: 0.01, DropMultiplierCap: 1.5,
		},
	}
	weapon := content.Weapon{DefenseChance: content.DefenseChance{Parry: 0.2, Dodge: 0.1}}
	got := map[string]string{}
	for _, d := range derivedStats(rules, weapon, 14, 20, 0, 10) {
		got[d.Name] = d.Value
		if d.Name == "功速" && d.Cap != "-30%" {
			t.Errorf("功速上限 = %q", d.Cap)
		}
	}
	for name, want := range map[string]string{
		"暴擊率":  "10%", // 5% + (20-10)*0.3% + 10*0.2%
		"功速":   "-5%",
		"招架率":  "30%", // 20% + 20*0.5%
		"閃避率":  "20%",
		"部位傷害": "+30%",
	} {
		if got[name] != want {
			t.Errorf("%s = %q，要 %q", name, got[name], want)
		}
	}
	if _, ok := got["格擋率"]; ok {
		t.Error("武器不能格擋時不該列出格擋率")
	}
}
