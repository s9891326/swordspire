package content

// DurabilityRules 是武器耐久與碎裂（CRF-10）的數值。
type DurabilityRules struct {
	// BasicWear 與 SkillWear 是普通攻擊與劍技每次出手消耗的耐久；招式可用 Skill.Wear 覆寫。
	BasicWear int
	SkillWear int
	// WarnPercent 是耐久低於上限這個百分比時顯示警告。
	WarnPercent int
}

// Warn 回報耐久 durability／max 是否低到要警告。
func (r DurabilityRules) Warn(durability, max int) bool {
	return max > 0 && durability*100 < r.WarnPercent*max
}

// SkillWearOf 回傳劍技每次出手消耗的耐久。
func (r DurabilityRules) SkillWearOf(s Skill) int {
	if s.Wear > 0 {
		return s.Wear
	}
	return r.SkillWear
}

func parseDurabilityRules(parent *object, key string) DurabilityRules {
	o := parent.optionalObject(key)
	if o == nil {
		return DurabilityRules{}
	}
	defer o.done()
	return DurabilityRules{
		BasicWear:   o.integer("basic_wear", 0),
		SkillWear:   o.integer("skill_wear", 0),
		WarnPercent: o.integer("warn_percent", 0),
	}
}

// parseFist 讀取拳頭（CBT-23）：主手沒有武器時使用的普通攻擊與防禦機率，可省略。
func parseFist(parent *object, key string) *Weapon {
	o := parent.optionalObject(key)
	if o == nil {
		return nil
	}
	defer o.done()
	w := Weapon{ID: "fist", Name: o.str("name")}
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
	return &w
}
