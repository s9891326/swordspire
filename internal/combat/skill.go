package combat

import (
	"errors"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// Skill 是參戰者可施放的劍技。
type Skill struct {
	ID     string
	Attack Attack
	SPCost int
	// Cooldown 自指令被接受的 tick 起算，經過這麼多 tick 後可再次施放。
	Cooldown Tick
	// Telegraph 是開始施放時附在事件上的預兆文字，沒有預兆時為空。
	Telegraph string
	// ComboFrom 是可接續的劍技 ID。
	ComboFrom []string
	// Wear 大於 0 時覆寫每次施放消耗的武器耐久。
	Wear int
}

// SkillFromContent 將資料檔的招式轉成引擎使用的定義。
func SkillFromContent(s content.Skill) Skill {
	skill := Skill{
		ID: s.ID,
		Attack: Attack{
			Type:          s.AttackType,
			Multiplier:    s.Multiplier,
			Windup:        Tick(s.Windup),
			Recovery:      Tick(s.Recovery),
			Hits:          s.Hits,
			HitInterval:   Tick(s.HitInterval),
			Interruptible: s.Interruptible,
			Unparryable:   !s.Parryable,
			Unblockable:   !s.Blockable,
			Area:          s.Target == content.Area,

			PartMultiplier: s.PartMultiplier,
		},
		SPCost:    s.SPCost,
		Cooldown:  Tick(s.Cooldown),
		ComboFrom: s.ComboFrom,
		Wear:      s.Wear,
	}
	if s.Inflict != nil {
		skill.Attack.Inflict, skill.Attack.InflictChance = s.Inflict.Status, s.Inflict.Chance
	}
	if s.Summon != nil {
		skill.Attack.SummonID, skill.Attack.SummonCount, skill.Attack.SummonMax = s.Summon.MonsterID, s.Summon.Count, s.Summon.Max
	}
	return skill
}

// skill 回傳 f 擁有的指定劍技。
func (f *fighter) skill(id string) (Skill, bool) {
	i := slices.IndexFunc(f.Skills, func(s Skill) bool { return s.ID == id })
	if i < 0 {
		return Skill{}, false
	}
	return f.Skills[i], true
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

// score 是自動戰鬥比較劍技用的分數：總倍率乘上打得到的敵人數（單體為 1）。
func (s Skill) score(enemies int) float64 {
	total := s.Attack.Multiplier * float64(max(1, s.Attack.Hits))
	if s.Attack.Area {
		total *= float64(enemies)
	}
	return total
}
