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

// Weapon 是一種武器與它的劍技。
type Weapon struct {
	ID       string
	Name     string
	SkillIDs []string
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

// AutoRules 是自動戰鬥共用的數值，機率介於 0 到 1。
type AutoRules struct {
	SPReserve            int     // 施放劍技後保留給防禦的 SP
	AgilityChance        float64 // 每點敏捷增加的招架與迴避機率
	ReactionCap          float64 // 招架與迴避機率各自的上限
	DefendParryBonus     float64 // 以下三項是自動防禦模式增加的機率
	DefendDodgeBonus     float64
	DefendBlockBonus     float64
	DefenderTargetChance float64 // 怪物單體攻擊指向自動防禦者的機率
	PotionHPRatio        float64 // HP 比例低於此值時自動喝回復藥水
	BleedPotionHPRatio   float64 // 出血中 HP 比例低於此值時就使用回復藥水止血
}

// CombatRules 是整場戰鬥共用的數值。
type CombatRules struct {
	// SP 回復量，單位是每 10 tick（1 秒）回復的點數。
	SPRegenIdle int
	SPRegenBusy int
	// BreakDuration 是攻擊被招架後的破綻時間。
	BreakDuration int
	// AIStaleTicks 是怪物招式閒置到選招權重加倍所需的 tick 數。
	AIStaleTicks int
	// ParryThreat 是招架成功增加的仇恨。
	ParryThreat int
	// ReconnectTicks 是戰鬥中斷線後可接回的時限。
	ReconnectTicks int
	// RestMinTicks 是整備點停留多久後隊長才能按繼續。
	RestMinTicks int
	// RefillPercents 是整備點自動補給可選的 HP 百分比門檻，遞增；「關閉」固定可選。
	RefillPercents []int
	// StageEventChance 是過關進整備點時觸發關卡間事件的機率；0 代表沒有事件。
	StageEventChance float64
	Switch           SwitchRules
	Dodge            Reaction
	Parry            Reaction
	Block            Block
	Auto             AutoRules
	// ReviveRatio 是過關後倒地角色起身時的 HP 比例。
	ReviveRatio float64
	Damage      DamageRules
	Attributes  AttributeRules
	// Floors 依序是第 1 層起每層的敵人；超出清單的樓層尚無內容。
	Floors []Floor
	// Status 與 Combo 是狀態異常與連擊的數值。
	Status StatusRules
	Combo  ComboRules
	// BossEvery 是每隔幾層有一隻樓層 BOSS，擊敗後解鎖下一個起始層。
	BossEvery    int
	PartyScaling PartyScaling
}

// Floor 是一層的敵人，依進場順序。
type Floor struct {
	MonsterIDs []string
}

// FloorMonsters 回傳第 floor 層的敵人 ID；該層沒有內容時 ok 為 false。
func (r CombatRules) FloorMonsters(floor int) (ids []string, ok bool) {
	if floor < 1 || floor > len(r.Floors) {
		return nil, false
	}
	return r.Floors[floor-1].MonsterIDs, true
}

// IsBossFloor 回報 floor 是否為樓層 BOSS 所在的層。
func (r CombatRules) IsBossFloor(floor int) bool {
	return r.BossEvery > 0 && floor > 0 && floor%r.BossEvery == 0
}

// StartFloors 回傳解鎖到 unlocked 為止的起始層：第 1 層，以及每個 BOSS 層的下一層。
func (r CombatRules) StartFloors(unlocked int) []int {
	out := []int{1}
	for f := r.BossEvery + 1; r.BossEvery > 0 && f <= unlocked; f += r.BossEvery {
		out = append(out, f)
	}
	return out
}

// SwitchRules 是切換的數值。
type SwitchRules struct {
	DamageMultiplier float64 // 隊友命中破綻中敵人的傷害倍率，至少 1
	SPRestore        int     // 被接手的招架者回復的 SP
}

// PartyScaling 是敵人依隊伍人數的縮放，以超過 1 人的每位成員計。
type PartyScaling struct {
	HPPerMember    float64 // HP 增加的比例
	HastePerMember float64 // 招式硬直與冷卻縮短的比例
}

// maxHastePerMember 是 HastePerMember 的上限（不含），避免滿隊時硬直與冷卻歸零。
const maxHastePerMember = 0.2

// DamageRules 是傷害公式的共用數值。
type DamageRules struct {
	CriticalChance     float64 // 0 到 1
	CriticalMultiplier float64 // 至少 1
	WeaknessMultiplier float64 // 至少 1
	VarianceMin        float64 // 傷害浮動下限
	VarianceMax        float64 // 傷害浮動上限
}

// AttributeRules 是能力值的效果。力量與敏捷超過基準值的部分才有加成，體力、精神、幸運每點都有。
type AttributeRules struct {
	AgilityBaseline    int
	SpeedPerAgility    float64 // 每點敏捷縮短攻擊前搖與硬直的比例
	SpeedCap           float64 // 小於 1
	CriticalPerAgility float64 // 每點敏捷增加的暴擊率
	CriticalCap        float64
	StrengthBaseline   int
	BreakPerStrength   float64 // 每點力量延長招架破綻的 tick
	BreakCap           int
	// PartPerStrength 是每點超過基準的力量讓部位傷害增加的比例。
	PartPerStrength float64
	VitalityHP      int // 每點體力增加的最大 HP
	// VitalityPerDefense 是增加 1 點防禦需要的體力；0 代表體力不加防禦。
	VitalityPerDefense int
	SpiritSP           int     // 每點精神增加的最大 SP
	SpiritRegen        float64 // 每點精神增加的 SP 回復量比例
	SpiritRegenCap     float64
	CriticalPerLuck    float64 // 每點幸運增加的暴擊率
	LuckCriticalCap    float64
	DropPerLuck        float64 // 每點幸運增加的掉落倍率
	DropMultiplierCap  float64
}

// CharacterRules 是角色的成長數值。
type CharacterRules struct {
	Base     BaseStats
	PerLevel LevelGain
	Level    LevelCurve
	// SkillSlots 是劍技欄位數（CHR-05）。
	SkillSlots int
	// StarterItems 是建立角色時持有的素材與消耗品。
	StarterItems []ItemStack
	// Forging 是鍛造熟練度的數值。
	Forging ForgingRules
	// Enhance 是武器強化的數值；沒有設定時不能強化。
	Enhance EnhanceRules
	// SalvageRatio 是分解時拆回配方素材的比例，每種素材無條件捨去；0 代表不能分解。
	SalvageRatio float64
}

// BaseStats 是 1 級角色的能力值。
type BaseStats struct {
	HP       int
	SP       int
	Strength int
	Agility  int
}

// LevelGain 是每升一級的收穫。
type LevelGain struct {
	HP              int
	SP              int
	AttributePoints int
}

// LevelCurve 是升級需要的經驗：等級 L 升到 L+1 需要 ExpBase + ExpStep×(L−1)。
type LevelCurve struct {
	Max     int
	ExpBase int
	ExpStep int
}

// Reaction 是迴避或招架的數值。時間單位是 tick。
type Reaction struct {
	Windup   int // 下指令到窗口開啟
	Window   int // 窗口長度
	Recovery int
	SPCost   int
}

// Block 是格擋的數值。時間單位是 tick。
type Block struct {
	Windup           int
	Recovery         int     // 主動解除後的硬直
	DamageMultiplier float64 // 格擋時承受傷害的倍率
	SPDrain          int     // 每 10 tick 消耗的 SP
	SPPerHit         int     // 每擋下一段判定額外消耗的 SP
	BreakRecovery    int     // 破防後的硬直
}

// rules 目錄中固定的 ID。
const (
	combatRulesID    = "combat"
	characterRulesID = "character"
)

func parseSkill(o *object, id string) Skill {
	s := parseSkillFields(o, id)
	parseCombatExtras(o, &s)
	if _, ok := o.fields["part_multiplier"]; ok {
		s.PartMultiplier = o.positive("part_multiplier")
	}
	if so := o.optionalObject("summon"); so != nil {
		s.Summon = &Summon{MonsterID: so.str("monster"), Count: so.integer("count", 1), Max: so.integer("max", 1)}
		if s.Summon.Max < s.Summon.Count {
			so.failField("max", "不可小於 count")
		}
		if s.Target != Area {
			o.failField("target", "召喚招式必須是 %s", Area)
		}
		so.done()
		sum, where := *s.Summon, so
		o.l.late = append(o.l.late, func(c *Content) {
			m, ok := c.Monsters[sum.MonsterID]
			if !ok {
				where.failField("monster", "找不到怪物 %q", sum.MonsterID)
				return
			}
			for _, mv := range m.Moves {
				if c.Skills[mv.SkillID].Summon != nil {
					where.failField("monster", "被召喚的怪物 %q 不可再召喚", sum.MonsterID)
					return
				}
			}
		})
	}
	return s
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
		Interruptible: o.boolean("interruptible"),
		Parryable:     o.boolean("parryable"),
		Blockable:     o.boolean("blockable"),
		Target:        o.targetType("target"),
		Motion:        o.str("motion"),
	}
}

func parseWeapon(o *object, id string, c *Content) Weapon {
	w := Weapon{ID: id, Name: o.str("name")}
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

// parseRefillPercents 讀取自動補給門檻：1～100 的遞增整數，可省略。
func parseRefillPercents(o *object, key string) []int {
	var out []int
	for _, e := range o.optionalList(key) {
		var v int
		if e.node.Decode(&v) != nil || v < 1 || v > 100 || (len(out) > 0 && v <= out[len(out)-1]) {
			o.failField(key, "必須是 1～100 的遞增整數")
			return nil
		}
		out = append(out, v)
	}
	return out
}

// parseFloors 讀取每層的敵人：清單第 i 項是第 i+1 層。
func parseFloors(o *object, c *Content) []Floor {
	list := o.list("floors")
	if list != nil && len(list) == 0 {
		o.failField("floors", "至少需要一層")
	}
	var floors []Floor
	for _, e := range list {
		f := e.object()
		if f == nil {
			floors = append(floors, Floor{})
			continue
		}
		var floor Floor
		monsters := f.list("monsters")
		if monsters != nil && len(monsters) == 0 {
			f.failField("monsters", "至少需要一隻怪物")
		}
		for _, m := range monsters {
			id := m.str()
			if _, ok := c.Monsters[id]; id != "" && !ok {
				m.fail("找不到怪物 %q", id)
			}
			floor.MonsterIDs = append(floor.MonsterIDs, id)
		}
		f.done()
		floors = append(floors, floor)
	}
	return floors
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

func parseCombatRules(o *object, c *Content) CombatRules {
	r := CombatRules{SPRegenIdle: o.integer("sp_regen_idle", 1), SPRegenBusy: o.integer("sp_regen_busy", 0)}
	r.BreakDuration = o.integer("break_duration", 1)
	r.AIStaleTicks = o.integer("ai_stale_ticks", 1)
	r.ParryThreat = o.integer("parry_threat", 0)
	r.ReconnectTicks = o.integer("reconnect_ticks", 1)
	r.RestMinTicks = o.integer("rest_min_ticks", 0)
	r.ReviveRatio = o.chance("revive_hp_ratio")
	r.RefillPercents = parseRefillPercents(o, "auto_refill_percents")
	if _, ok := o.fields["stage_event_chance"]; ok {
		r.StageEventChance = o.chance("stage_event_chance")
	}
	r.Switch = parseSwitchRules(o, "switch")
	r.Dodge = parseReaction(o, "dodge")
	r.Parry = parseReaction(o, "parry")
	r.Block = parseBlock(o, "block")
	r.Auto = parseAutoRules(o, "auto")
	r.Status = parseStatusRules(o, "status")
	r.Combo = parseComboRules(o, "combo")
	r.Damage = parseDamageRules(o, "damage")
	r.Attributes = parseAttributeRules(o, "attributes")
	r.PartyScaling = parsePartyScaling(o, "party_scaling")
	r.BossEvery = o.integer("boss_every", 1)
	r.Floors = parseFloors(o, c)
	if r.BossEvery > 0 && len(r.Floors)%max(1, r.BossEvery) != 0 {
		o.failField("floors", "層數必須是 boss_every（%d）的倍數，最後一層才是樓層 BOSS", r.BossEvery)
	}
	// 需求：招架窗口比迴避窄。
	if r.Dodge.Window > 0 && r.Parry.Window >= r.Dodge.Window {
		o.failField("parry", "window 必須小於 dodge 的 window")
	}
	// 需求：未行動時回復較快。idle 為 0 表示該欄讀取失敗，已回報過。
	if r.SPRegenIdle > 0 && r.SPRegenBusy >= r.SPRegenIdle {
		o.failField("sp_regen_busy", "必須小於 sp_regen_idle")
	}
	return r
}

func parseSwitchRules(parent *object, key string) SwitchRules {
	o := parent.object(key)
	if o == nil {
		return SwitchRules{}
	}
	defer o.done()
	s := SwitchRules{DamageMultiplier: o.positive("damage_multiplier"), SPRestore: o.integer("sp_restore", 0)}
	// 值為 0 表示該欄讀取失敗，已回報過。
	if s.DamageMultiplier > 0 && s.DamageMultiplier < 1 {
		o.failField("damage_multiplier", "必須至少為 1")
	}
	return s
}

func parsePartyScaling(parent *object, key string) PartyScaling {
	o := parent.object(key)
	if o == nil {
		return PartyScaling{}
	}
	defer o.done()
	s := PartyScaling{HPPerMember: o.number("hp_per_member"), HastePerMember: o.number("haste_per_member")}
	if s.HastePerMember >= maxHastePerMember {
		o.failField("haste_per_member", "必須小於 %v", maxHastePerMember)
	}
	return s
}

func parseDamageRules(parent *object, key string) DamageRules {
	o := parent.object(key)
	if o == nil {
		return DamageRules{}
	}
	defer o.done()
	d := DamageRules{
		CriticalChance:     o.ratio("critical_chance"),
		CriticalMultiplier: o.positive("critical_multiplier"),
		WeaknessMultiplier: o.positive("weakness_multiplier"),
		VarianceMin:        o.positive("variance_min"),
		VarianceMax:        o.positive("variance_max"),
	}
	// 值為 0 表示該欄讀取失敗，已回報過。
	if d.CriticalMultiplier > 0 && d.CriticalMultiplier < 1 {
		o.failField("critical_multiplier", "必須至少為 1")
	}
	if d.WeaknessMultiplier > 0 && d.WeaknessMultiplier < 1 {
		o.failField("weakness_multiplier", "必須至少為 1")
	}
	if d.VarianceMax > 0 && d.VarianceMin > d.VarianceMax {
		o.failField("variance_min", "不可大於 variance_max")
	}
	return d
}

func parseAttributeRules(parent *object, key string) AttributeRules {
	o := parent.object(key)
	if o == nil {
		return AttributeRules{}
	}
	defer o.done()
	a := AttributeRules{
		AgilityBaseline:    o.integer("agility_baseline", 0),
		SpeedPerAgility:    o.ratio("speed_per_agility"),
		SpeedCap:           o.ratio("speed_cap"),
		CriticalPerAgility: o.ratio("critical_per_agility"),
		CriticalCap:        o.ratio("critical_cap"),
		StrengthBaseline:   o.integer("strength_baseline", 0),
		BreakPerStrength:   o.number("break_per_strength"),
		BreakCap:           o.integer("break_cap", 0),
	}
	if _, ok := o.fields["part_per_strength"]; ok {
		a.PartPerStrength = o.number("part_per_strength")
	}
	a.VitalityHP = o.optionalInteger("vitality_hp", 1)
	a.VitalityPerDefense = o.optionalInteger("vitality_per_defense", 1)
	a.SpiritSP = o.optionalInteger("spirit_sp", 1)
	a.SpiritRegen = optionalRatio(o, "spirit_regen")
	a.SpiritRegenCap = optionalRatio(o, "spirit_regen_cap")
	a.CriticalPerLuck = optionalRatio(o, "critical_per_luck")
	a.LuckCriticalCap = optionalRatio(o, "luck_critical_cap")
	a.DropPerLuck = optionalRatio(o, "drop_per_luck")
	if _, ok := o.fields["drop_multiplier_cap"]; ok {
		if a.DropMultiplierCap = o.positive("drop_multiplier_cap"); a.DropMultiplierCap > 0 && a.DropMultiplierCap < 1 {
			o.failField("drop_multiplier_cap", "必須至少為 1")
		}
	}

	if a.SpeedCap >= 1 {
		o.failField("speed_cap", "必須小於 1")
	}
	return a
}

func parseCharacterRules(o *object, c *Content) CharacterRules {
	r := CharacterRules{SkillSlots: o.integer("skill_slots", 1), StarterItems: parseStarterItems(o, c), Forging: parseForging(o), Enhance: parseEnhance(o, c), SalvageRatio: parseSalvageRatio(o)}
	if b := o.object("base"); b != nil {
		r.Base = BaseStats{
			HP: b.integer("hp", 1), SP: b.integer("sp", 0),
			Strength: b.integer("strength", 0), Agility: b.integer("agility", 0),
		}
		b.done()
	}
	if g := o.object("per_level"); g != nil {
		r.PerLevel = LevelGain{
			HP: g.integer("hp", 0), SP: g.integer("sp", 0),
			AttributePoints: g.integer("attribute_points", 0),
		}
		g.done()
	}
	if l := o.object("level"); l != nil {
		r.Level = LevelCurve{
			Max: l.integer("max", 1), ExpBase: l.integer("exp_base", 1), ExpStep: l.integer("exp_step", 0),
		}
		l.done()
	}
	return r
}

func parseAutoRules(parent *object, key string) AutoRules {
	o := parent.object(key)
	if o == nil {
		return AutoRules{}
	}
	defer o.done()
	return AutoRules{
		SPReserve:            o.integer("sp_reserve", 0),
		AgilityChance:        o.ratio("agility_chance"),
		ReactionCap:          o.ratio("reaction_cap"),
		DefendParryBonus:     o.ratio("defend_parry_bonus"),
		DefendDodgeBonus:     o.ratio("defend_dodge_bonus"),
		DefendBlockBonus:     o.ratio("defend_block_bonus"),
		DefenderTargetChance: o.ratio("defender_target_chance"),
		PotionHPRatio:        o.ratio("potion_hp_ratio"),
		BleedPotionHPRatio:   optionalRatio(o, "bleed_potion_hp_ratio"),
	}
}

// optionalRatio 讀取 0 到 1 的比例；省略時為 0。
func optionalRatio(o *object, key string) float64 {
	if _, ok := o.fields[key]; !ok {
		return 0
	}
	return o.ratio(key)
}

func parseReaction(parent *object, key string) Reaction {
	o := parent.object(key)
	if o == nil {
		return Reaction{}
	}
	defer o.done()
	return Reaction{
		Windup:   o.integer("windup", 1),
		Window:   o.integer("window", 1),
		Recovery: o.integer("recovery", 0),
		SPCost:   o.integer("sp_cost", 0),
	}
}

func parseBlock(parent *object, key string) Block {
	o := parent.object(key)
	if o == nil {
		return Block{}
	}
	defer o.done()
	b := Block{
		Windup:           o.integer("windup", 1),
		Recovery:         o.integer("recovery", 0),
		DamageMultiplier: o.positive("damage_multiplier"),
		SPDrain:          o.integer("sp_drain", 1),
		SPPerHit:         o.integer("sp_per_hit", 0),
		BreakRecovery:    o.integer("break_recovery", 1),
	}
	if b.DamageMultiplier >= 1 {
		o.failField("damage_multiplier", "必須小於 1")
	}
	return b
}
