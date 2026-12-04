package battle

import (
	"math/rand/v2"
	"testing"
)

// 進場時套用精神與幸運（CHR-07）。
func TestHeroExtraAttributes(t *testing.T) {
	c := towerContent(t)
	hero := testHero(c, "rapier")
	hero.Spirit, hero.Luck = 10, 20
	r, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if f := r.base[0]; f.SPRegenPct != 20 || f.CriticalBonus != 0.04 || r.dropRate[PlayerID(0)] != 1.2 {
		t.Errorf("回復 %d%%、暴擊 %v、掉落 %v", f.SPRegenPct, f.CriticalBonus, r.dropRate[PlayerID(0)])
	}
}
