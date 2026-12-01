package combat

import (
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
