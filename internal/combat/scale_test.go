package combat

import (
	"math"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func TestScaleForParty(t *testing.T) {
	scaling := content.PartyScaling{HPPerMember: 0.8, HastePerMember: 0.08}
	base := Fighter{MaxHP: 180, Attack: 18, Skills: []Skill{
		{ID: "bite", Attack: Attack{Windup: 12, Recovery: 10}, Cooldown: 60},
	}}
	tests := []struct {
		members, hp        int
		recovery, cooldown Tick
	}{
		{0, 180, 10, 60},
		{1, 180, 10, 60},
		{2, 324, 9, 55},
		{6, 900, 6, 36},
	}
	for _, tt := range tests {
		got := ScaleForParty(base, scaling, tt.members)
		s := got.Skills[0]
		if got.MaxHP != tt.hp || s.Attack.Recovery != tt.recovery || s.Cooldown != tt.cooldown ||
			s.Attack.Windup != 12 || got.Attack != 18 {
			t.Errorf("%d 人 = HP %d、%+v", tt.members, got.MaxHP, s)
		}
	}
	if base.MaxHP != 180 || base.Skills[0].Cooldown != 60 {
		t.Errorf("原本的怪物被修改：%+v", base)
	}
}

// 單人倍率：HP 倍率不隨人數變（人數的 HP 成長由 hp_per_member 負責），攻擊倍率隨人數線性回到 1。
func TestSoloFactors(t *testing.T) {
	scaling := content.PartyScaling{FullParty: 4}
	solo := &content.Solo{HP: 0.4, Attack: 0.7}
	for _, tt := range []struct {
		solo       *content.Solo
		members    int
		hp, attack float64
	}{
		{nil, 1, 1, 1},
		{solo, 1, 0.4, 0.7},
		{solo, 2, 0.4, 0.8},
		{solo, 4, 0.4, 1},
		{solo, 8, 0.4, 1},
	} {
		hp, attack := SoloFactors(tt.solo, scaling, tt.members)
		if math.Abs(hp-tt.hp) > 1e-9 || math.Abs(attack-tt.attack) > 1e-9 {
			t.Errorf("%d 人 = %v, %v，want %v, %v", tt.members, hp, attack, tt.hp, tt.attack)
		}
	}
}

// HP 與攻擊分開縮放，部位耐久跟著 HP，召喚的小怪一併縮放。
func TestScaleStats(t *testing.T) {
	cub := Fighter{MaxHP: 100, Attack: 10}
	base := Fighter{MaxHP: 1000, Attack: 50, Parts: []Part{{MaxHP: 200}}, Summons: map[string]Fighter{"cub": cub}}
	got := ScaleStats(base, 0.5, 0.8)
	if got.MaxHP != 500 || got.Attack != 40 || got.Parts[0].MaxHP != 100 ||
		got.Summons["cub"].MaxHP != 50 || got.Summons["cub"].Attack != 8 {
		t.Errorf("縮放後 = %+v", got)
	}
	if base.Parts[0].MaxHP != 200 || base.Summons["cub"].MaxHP != 100 {
		t.Errorf("原本的怪物被修改 = %+v", base)
	}
}
