package battle

import (
	"testing"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

func TestApplyEffects(t *testing.T) {
	f := combat.Fighter{Auto: &combat.Auto{}}
	applyEffects(&f, content.Effects{DodgeChance: 0.1, SPRegen: 3, ParryAttack: 0.25, ParryDuration: 30})
	if f.Auto.DodgeBonus != 0.1 || f.SPRegenBonus != 3 {
		t.Errorf("Fighter = %+v / %+v", f, f.Auto)
	}
	if f.ParryBoost == nil || f.ParryBoost.Ratio != 0.25 || f.ParryBoost.Duration != 30 {
		t.Errorf("ParryBoost = %+v", f.ParryBoost)
	}

	g := combat.Fighter{Auto: &combat.Auto{}}
	applyEffects(&g, content.Effects{})
	if g.ParryBoost != nil || g.SPRegenBonus != 0 || g.Auto.DodgeBonus != 0 {
		t.Errorf("沒有特效時不應改動：%+v", g)
	}
}
