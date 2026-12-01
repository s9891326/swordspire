package combat

import (
	"errors"

	"github.com/s9891326/swordspire/internal/content"
)

// Skill 是參戰者可施放的劍技。
type Skill struct {
	ID     string
	Attack Attack
	SPCost int
	// Cooldown 自指令被接受的 tick 起算，經過這麼多 tick 後可再次施放。
	Cooldown Tick
}

// SkillFromContent 將資料檔的招式轉成引擎使用的定義。
func SkillFromContent(s content.Skill) Skill {
	return Skill{
		ID: s.ID,
		Attack: Attack{
			Type:          s.AttackType,
			Multiplier:    s.Multiplier,
			Windup:        Tick(s.Windup),
			Recovery:      Tick(s.Recovery),
			Hits:          s.Hits,
			HitInterval:   Tick(s.HitInterval),
			Interruptible: s.Interruptible,
		},
		SPCost:   s.SPCost,
		Cooldown: Tick(s.Cooldown),
	}
}

func (s Skill) validate() error {
	switch {
	case s.ID == "":
		return errors.New("缺少 ID")
	case s.SPCost < 0 || s.Cooldown < 0:
		return errors.New("SP 消耗與冷卻不可為負")
	}
	return s.Attack.validate()
}
