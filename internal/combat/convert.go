package combat

import (
	"fmt"
	"math"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// 本檔把 content 的內容定義轉成引擎使用的規則與戰鬥者設定。

// RulesFromContent 將資料檔的戰鬥數值轉成引擎使用的定義。
func RulesFromContent(r content.CombatRules) Rules {
	return Rules{
		CriticalChance:     r.Damage.CriticalChance,
		CriticalMultiplier: r.Damage.CriticalMultiplier,
		WeaknessMultiplier: r.Damage.WeaknessMultiplier,
		VarianceMin:        r.Damage.VarianceMin,
		VarianceMax:        r.Damage.VarianceMax,

		SPRegenIdle:      r.SPRegenIdle,
		SPRegenBusy:      r.SPRegenBusy,
		BreakDuration:    Tick(r.BreakDuration),
		AIStaleTicks:     Tick(r.AIStaleTicks),
		ParryThreat:      r.ParryThreat,
		SwitchMultiplier: r.Switch.DamageMultiplier,
		SwitchSP:         r.Switch.SPRestore,
		ReviveRatio:      r.ReviveRatio,
		Auto:             AutoRulesFromContent(r),

		PartPerStrength:  r.Attributes.PartPerStrength,
		StrengthBaseline: r.Attributes.StrengthBaseline,

		Status: r.Status,
		Combo:  r.Combo,

		BasicWear: r.Durability.BasicWear,
		SkillWear: r.Durability.SkillWear,
	}
}

// AutoRulesFromContent 將資料檔的自動戰鬥數值轉成引擎使用的定義。
func AutoRulesFromContent(r content.CombatRules) AutoRules {
	return AutoRules(r.Auto)
}

// CharacterFromContent 依武器補上角色的普通攻擊、劍技、防禦動作與自動戰鬥設定。
// base 提供 ID、隊伍與能力值；skills 需包含武器的所有劍技。
func CharacterFromContent(base Fighter, w content.Weapon, skills map[string]content.Skill, r content.CombatRules, mode Mode, agility int) (Fighter, error) {
	f := base
	f.BasicAttack = Attack{
		Type:          w.BasicAttack.AttackType,
		Multiplier:    w.BasicAttack.Multiplier,
		Windup:        Tick(w.BasicAttack.Windup),
		Recovery:      Tick(w.BasicAttack.Recovery),
		Interruptible: w.BasicAttack.Interruptible,
	}
	f.Skills = nil
	for _, id := range w.SkillIDs {
		def, ok := skills[id]
		if !ok {
			return Fighter{}, fmt.Errorf("武器 %q：找不到招式 %q", w.ID, id)
		}
		f.Skills = append(f.Skills, SkillFromContent(def))
	}
	f.Defenses = DefensesFromContent(r)
	applyAttributes(&f, r.Attributes, agility)
	f.Auto = &Auto{
		Mode:        mode,
		Agility:     agility,
		ParryChance: w.DefenseChance.Parry,
		DodgeChance: w.DefenseChance.Dodge,
		BlockChance: w.DefenseChance.Block,
	}
	return f, nil
}

// applyAttributes 套用力量與敏捷超過基準值的效果：敏捷縮短攻擊的前搖與硬直並提高暴擊率，
// 力量延長招架成功時的破綻。
func applyAttributes(f *Fighter, r content.AttributeRules, agility int) {
	quickness := float64(max(0, agility-r.AgilityBaseline))
	f.CriticalBonus = min(r.CriticalCap, quickness*r.CriticalPerAgility)
	might := float64(max(0, f.Strength-r.StrengthBaseline))
	f.BreakBonus = Tick(min(float64(r.BreakCap), math.Floor(might*r.BreakPerStrength)))

	speed := min(r.SpeedCap, quickness*r.SpeedPerAgility)
	shorten := func(t, minimum Tick) Tick {
		return max(minimum, Tick(math.Round(float64(t)*(1-speed))))
	}
	f.BasicAttack.Windup = shorten(f.BasicAttack.Windup, 1)
	f.BasicAttack.Recovery = shorten(f.BasicAttack.Recovery, 0)
	for i := range f.Skills {
		f.Skills[i].Attack.Windup = shorten(f.Skills[i].Attack.Windup, 1)
		f.Skills[i].Attack.Recovery = shorten(f.Skills[i].Attack.Recovery, 0)
	}
}

// ApplyExtraAttributes 套用精神與幸運在戰鬥中的效果（CHR-07）：精神提高 SP 回復量，幸運提高暴擊率。
// 體力與精神提供的最大 HP、SP 與防禦由呼叫端算進能力值。需在 CharacterFromContent 之後呼叫一次。
func ApplyExtraAttributes(f *Fighter, r content.AttributeRules, spirit, luck int) {
	regen := min(r.SpiritRegenCap, float64(max(0, spirit))*r.SpiritRegen)
	f.SPRegenPct = int(math.Round(regen * 100))
	f.CriticalBonus = min(1, f.CriticalBonus+min(r.LuckCriticalCap, float64(max(0, luck))*r.CriticalPerLuck))
}

// DropMultiplier 回傳幸運讓角色自己的掉落機率乘上的倍率，至少 1。
func DropMultiplier(r content.AttributeRules, luck int) float64 {
	return max(1, min(r.DropMultiplierCap, 1+float64(max(0, luck))*r.DropPerLuck))
}

// moveFromContent 將資料檔的怪物招式轉成 AI 招式。
func moveFromContent(m content.Move) Move {
	move := Move{SkillID: m.SkillID, Weight: m.Weight}
	if t := m.Trick; t != nil {
		move.Trick = &Trick{Chance: t.Chance, Lead: Tick(t.Lead), Into: t.Into}
	}
	return move
}

// MonsterFromContent 將資料檔的怪物轉成參戰者。skills 需包含怪物用到的所有招式。
// 怪物只使用招式，沒有普通攻擊、SP 與防禦動作。
func MonsterFromContent(m content.Monster, skills map[string]content.Skill, id, team string) (Fighter, error) {
	f := Fighter{
		ID: id, Team: team,
		MaxHP: m.Stats.HP, Attack: m.Stats.Attack, Defense: m.Stats.Defense,
		Weaknesses: m.Weaknesses, Immune: m.Immune,
		FleeAfter: Tick(m.FleeAfter),
	}
	// 所有階段用到的招式都要進劍技清單；同一招式在各階段共用一份預兆。
	groups := [][]content.Move{m.Moves}
	for _, p := range m.Phases {
		groups = append(groups, p.Moves)
	}
	for _, group := range groups {
		for _, move := range group {
			if slices.ContainsFunc(f.Skills, func(s Skill) bool { return s.ID == move.SkillID }) {
				continue
			}
			def, ok := skills[move.SkillID]
			if !ok {
				return Fighter{}, fmt.Errorf("怪物 %q：找不到招式 %q", m.ID, move.SkillID)
			}
			skill := SkillFromContent(def)
			skill.Telegraph = move.Telegraph
			f.Skills = append(f.Skills, skill)
		}
	}
	for _, move := range m.Moves {
		f.Moves = append(f.Moves, moveFromContent(move))
	}
	bossFromContent(&f, m)
	for _, p := range m.Parts {
		f.Parts = append(f.Parts, partFromContent(p))
	}
	f.LastHit = m.LastHitDrop != nil
	return f, nil
}
