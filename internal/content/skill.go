package content

import "slices"

// Skill 是一個招式。時間單位是 tick（100ms）。
type Skill struct {
	ID            string
	Name          string
	AttackType    AttackType
	Windup        int     // 下指令到第一段判定
	Hits          int     // 判定次數
	HitInterval   int     // 相鄰兩段判定的間隔
	Multiplier    float64 // 每一段的倍率
	SPCost        int
	Recovery      int // 最後一段判定後的硬直
	Cooldown      int // 自下指令起算
	Interruptible bool
}

// Weapon 是一種武器與它的劍技。
type Weapon struct {
	ID       string
	Name     string
	SkillIDs []string
}

// CombatRules 是整場戰鬥共用的數值。
type CombatRules struct {
	// SP 回復量，單位是每 10 tick（1 秒）回復的點數。
	SPRegenIdle int
	SPRegenBusy int
}

// combatRulesID 是 rules 目錄中戰鬥數值的固定 ID。
const combatRulesID = "combat"

func parseSkill(o *object, id string) Skill {
	return Skill{
		ID:            id,
		Name:          o.str("name"),
		AttackType:    o.attackType("attack_type"),
		Windup:        o.integer("windup", 1),
		Hits:          o.integer("hits", 1),
		HitInterval:   o.integer("hit_interval", 1),
		Multiplier:    o.positive("multiplier"),
		SPCost:        o.integer("sp_cost", 0),
		Recovery:      o.integer("recovery", 0),
		Cooldown:      o.integer("cooldown", 0),
		Interruptible: o.boolean("interruptible"),
	}
}

func parseWeapon(o *object, id string, c *Content) Weapon {
	w := Weapon{ID: id, Name: o.str("name")}
	skills := o.list("skills")
	if skills != nil && len(skills) == 0 {
		o.failField("skills", "至少需要一個招式")
	}
	for _, e := range skills {
		s := e.str()
		if s == "" {
			continue
		}
		if _, ok := c.Skills[s]; !ok {
			e.fail("找不到招式 %q", s)
		} else if slices.Contains(w.SkillIDs, s) {
			e.fail("重複的招式 %q", s)
		}
		w.SkillIDs = append(w.SkillIDs, s)
	}
	return w
}

func parseCombatRules(o *object) CombatRules {
	r := CombatRules{SPRegenIdle: o.integer("sp_regen_idle", 1), SPRegenBusy: o.integer("sp_regen_busy", 0)}
	// 需求：未行動時回復較快。idle 為 0 表示該欄讀取失敗，已回報過。
	if r.SPRegenIdle > 0 && r.SPRegenBusy >= r.SPRegenIdle {
		o.failField("sp_regen_busy", "必須小於 sp_regen_idle")
	}
	return r
}
