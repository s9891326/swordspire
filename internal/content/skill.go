package content

import "slices"

// TargetType 是招式的作用範圍。
type TargetType string

const (
	Single TargetType = "single" // 單體
	Area   TargetType = "area"   // 範圍：判定時所有存活的敵人
)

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
	Parryable     bool
	Blockable     bool
	Target        TargetType
	Motion        string // 戰報用的動作描述
	// Wear 是這招每次出手消耗的武器耐久；0 代表用共通值（DurabilityRules.SkillWear）。
	Wear int
	// PartMultiplier 是對怪物部位的傷害倍率；0 代表 1。
	PartMultiplier float64
	// Summon 非 nil 時，這個招式在判定時召喚小怪而不造成傷害；必須是範圍招式。
	Summon *Summon
	// Inflict 非 nil 時，命中（未被格擋）有機會施加狀態異常。
	Inflict *Inflict
	// ComboFrom 是可接續的招式：它們的硬直尾段可直接施放本招並縮短前搖。
	ComboFrom []string
}

// Summon 是召喚招式的內容：判定時加入 Count 隻 MonsterID，施放者名下同時最多 Max 隻。
type Summon struct {
	MonsterID string
	Count     int
	Max       int
}

// maxHastePerMember 是 HastePerMember 的上限（不含），避免滿隊時硬直與冷卻歸零。
const maxHastePerMember = 0.2

// rules 目錄中固定的 ID。
const (
	combatRulesID    = "combat"
	characterRulesID = "character"
)

func parseSkill(o *object, id string) Skill {
	s := parseSkillFields(o, id)
	parseCombatExtras(o, &s)
	if o.has("part_multiplier") {
		s.PartMultiplier = o.positive("part_multiplier")
	}
	if s.Summon = parseSummon(o); s.Summon != nil && s.Target != Area {
		o.failField("target", "召喚招式必須是 %s", Area)
	}
	return s
}

// parseSummon 讀取選填的 summon 欄位（招式與部位共用）；被召喚的怪物等怪物都讀完後再檢查。
func parseSummon(o *object) *Summon {
	so := o.optionalObject("summon")
	if so == nil {
		return nil
	}
	sum := &Summon{MonsterID: so.str("monster"), Count: so.integer("count", 1), Max: so.integer("max", 1)}
	if sum.Max < sum.Count {
		so.failField("max", "不可小於 count")
	}
	so.done()
	id := sum.MonsterID
	o.l.late = append(o.l.late, func(c *Content) {
		m, ok := c.Monsters[id]
		if !ok {
			so.failField("monster", "找不到怪物 %q", id)
			return
		}
		if canSummon(c, m) {
			so.failField("monster", "被召喚的怪物 %q 不可再召喚", id)
		}
	})
	return sum
}

// canSummon 回報怪物是否有招式或部位會召喚小怪。
func canSummon(c *Content, m Monster) bool {
	groups := [][]Move{m.Moves}
	for _, p := range m.Phases {
		groups = append(groups, p.Moves)
	}
	for _, g := range groups {
		if slices.ContainsFunc(g, func(mv Move) bool { return c.Skills[mv.SkillID].Summon != nil }) {
			return true
		}
	}
	return slices.ContainsFunc(m.Parts, func(p Part) bool { return p.Summon != nil })
}

func parseSkillFields(o *object, id string) Skill {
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
		Wear:          o.optionalInteger("wear", 1),
		Interruptible: o.boolean("interruptible"),
		Parryable:     o.boolean("parryable"),
		Blockable:     o.boolean("blockable"),
		Target:        o.targetType("target"),
		Motion:        o.str("motion"),
	}
}
