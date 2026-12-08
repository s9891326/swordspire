package content

import "slices"

// Weapon 是一種武器與它的劍技。
type Weapon struct {
	ID   string
	Name string
	// Description 是建立角色畫面的一句定位說明。
	Description string
	SkillIDs    []string
	// UnlockAt 是 SkillIDs 各劍技解鎖需要的熟練度；第一招為 0，之後不遞減。
	UnlockAt []int
	// BasicAttack 是普通攻擊：單段、單體、可招架可格擋。
	BasicAttack   BasicAttack
	DefenseChance DefenseChance
	// StarterEquipment 是以這把武器建立角色時穿上的裝備道具 ID。
	StarterEquipment []string
}

// BasicAttack 是武器的普通攻擊。時間單位是 tick。
type BasicAttack struct {
	AttackType    AttackType
	Windup        int
	Recovery      int
	Multiplier    float64
	Interruptible bool
	Motion        string // 戰報用的動作描述
}

// DefenseChance 是自動防禦判定的基礎成功率，0 表示不使用該動作。
type DefenseChance struct {
	Parry float64
	Dodge float64
	Block float64
}

func parseWeapon(o *object, id string, c *Content) Weapon {
	w := Weapon{ID: id, Name: o.str("name"), Description: o.str("description")}
	w.StarterEquipment = parseStarterEquipment(o, id, c)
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
	w.UnlockAt = parseUnlockAt(o, "unlock_at", len(skills))
	if b := o.object("basic_attack"); b != nil {
		w.BasicAttack = BasicAttack{
			AttackType:    b.attackType("attack_type"),
			Windup:        b.integer("windup", 1),
			Recovery:      b.integer("recovery", 0),
			Multiplier:    b.positive("multiplier"),
			Interruptible: b.boolean("interruptible"),
			Motion:        b.str("motion"),
		}
		b.done()
	}
	if d := o.object("defense_chance"); d != nil {
		w.DefenseChance = DefenseChance{Parry: d.ratio("parry"), Dodge: d.ratio("dodge"), Block: d.ratio("block")}
		d.done()
	}
	return w
}

// parseUnlockAt 讀取各劍技解鎖的熟練度，需與劍技一一對應。
func parseUnlockAt(o *object, key string, skills int) []int {
	elements := o.list(key)
	if elements == nil {
		return nil
	}
	if len(elements) != skills {
		o.failField(key, "數量必須與 skills 相同（%d 項）", skills)
	}
	var out []int
	previous := 0
	for i, e := range elements {
		v, ok := e.integer(0)
		if !ok {
			continue
		}
		switch {
		case i == 0 && v != 0:
			e.fail("第一招必須是 0")
		case v < previous:
			e.fail("不可小於前一項")
		}
		previous = v
		out = append(out, v)
	}
	return out
}
