package combat

import (
	"math"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

var extraRules = content.AttributeRules{
	SpiritRegen: 0.02, SpiritRegenCap: 0.6,
	CriticalPerLuck: 0.002, LuckCriticalCap: 0.2,
	DropPerLuck: 0.01, DropMultiplierCap: 1.5,
}

func TestExtraAttributes(t *testing.T) {
	tests := []struct {
		spirit, luck, regen int
		critical, drop      float64
	}{
		{0, 0, 0, 0.1, 1},
		{1, 1, 2, 0.102, 1.01},
		{30, 50, 60, 0.2, 1.5},
		{31, 100, 60, 0.3, 1.5},
		{100, 101, 60, 0.3, 1.5},
	}
	for _, tt := range tests {
		f := Fighter{CriticalBonus: 0.1} // 敏捷已提供的暴擊率
		ApplyExtraAttributes(&f, extraRules, tt.spirit, tt.luck)
		drop := DropMultiplier(extraRules, tt.luck)
		if f.SPRegenPct != tt.regen || math.Abs(f.CriticalBonus-tt.critical) > 1e-9 || math.Abs(drop-tt.drop) > 1e-9 {
			t.Errorf("精神 %d 幸運 %d：回復 %d%% 暴擊 %v 掉落 %v", tt.spirit, tt.luck, f.SPRegenPct, f.CriticalBonus, drop)
		}
	}
	if got := DropMultiplier(content.AttributeRules{}, 100); got != 1 {
		t.Errorf("沒有設定時的掉落倍率 = %v", got)
	}
}

func TestDropMultiplierRaisesChance(t *testing.T) {
	drops := []content.Drop{{ItemID: "pelt", Chance: 0.6}}
	if got := RollDrops(drops, 1, fixed(0.7)); got["pelt"] != 0 {
		t.Errorf("沒有幸運 = %v", got)
	}
	if got := RollDrops(drops, 1.5, fixed(0.7)); got["pelt"] != 1 {
		t.Errorf("倍率 1.5 = %v", got)
	}
}

// SP 回復的百分比加成累積到整數點，不因單一 tick 捨去。
func TestSPRegenPct(t *testing.T) {
	for _, tt := range []struct{ pct, want int }{{0, 80}, {2, 81}, {60, 128}} {
		rules := testRules()
		rules.SPRegenIdle = 8
		b := &Battle{rules: rules}
		f := &fighter{Fighter: Fighter{MaxSP: 1000, SPRegenPct: tt.pct}}
		f.Phase = PhaseReady
		for range 100 {
			b.regen(f)
		}
		if f.SP != tt.want {
			t.Errorf("加成 %d%%：100 tick 回復 %d，want %d", tt.pct, f.SP, tt.want)
		}
	}
}
