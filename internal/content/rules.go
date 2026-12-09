package content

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
	// AdvanceStages 是連續推進最多打的關數；過關並自動補給後有隊員 HP 低於上限的
	// AdvanceMinHP 倍時提前停下。
	AdvanceStages int
	AdvanceMinHP  float64
	// StageTimeLimit 是一關最多進行的 tick 數，滿了仍未分出勝負即強制撤退。
	StageTimeLimit int
	// RetreatCoinRatio 是撤退時本趟晶幣保留的比例，素材全部保留。
	RetreatCoinRatio float64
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
	// Status 與 Combo 是狀態異常與連擊的數值。
	Status StatusRules
	Combo  ComboRules
	// Durability 是武器耐久的數值；Fist 是拳頭，沒有設定時為 nil。
	Durability DurabilityRules
	Fist       *Weapon
	Tower      Tower
	// EventBoss 非 nil 時，每年固定期間可挑戰活動魔王（MON-07）。
	EventBoss    *EventBoss
	PartyScaling PartyScaling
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
	// FullParty 是怪物單人攻擊倍率（Monster.Solo.Attack）完全消失的人數，至少 2。
	FullParty int
}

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

func parseCombatRules(o *object, c *Content) CombatRules {
	r := CombatRules{SPRegenIdle: o.integer("sp_regen_idle", 1), SPRegenBusy: o.integer("sp_regen_busy", 0)}
	r.BreakDuration = o.integer("break_duration", 1)
	r.AIStaleTicks = o.integer("ai_stale_ticks", 1)
	r.ParryThreat = o.integer("parry_threat", 0)
	r.ReconnectTicks = o.integer("reconnect_ticks", 1)
	r.RestMinTicks = o.integer("rest_min_ticks", 0)
	r.ReviveRatio = o.chance("revive_hp_ratio")
	r.RefillPercents = parseRefillPercents(o, "auto_refill_percents")
	r.AdvanceStages = o.integer("advance_stages", 1)
	r.AdvanceMinHP = o.chance("advance_min_hp_ratio")
	r.StageTimeLimit = o.integer("stage_time_limit", 1)
	r.RetreatCoinRatio = o.chance("retreat_coin_ratio")
	if o.has("stage_event_chance") {
		r.StageEventChance = o.chance("stage_event_chance")
	}
	r.Switch = parseSwitchRules(o, "switch")
	r.Dodge = parseReaction(o, "dodge")
	r.Parry = parseReaction(o, "parry")
	r.Block = parseBlock(o, "block")
	r.Auto = parseAutoRules(o, "auto")
	r.Status = parseStatusRules(o, "status")
	r.Combo = parseComboRules(o, "combo")
	r.Durability = parseDurabilityRules(o, "durability")
	r.Fist = parseFist(o, "fist")
	r.Damage = parseDamageRules(o, "damage")
	r.Attributes = parseAttributeRules(o, "attributes")
	r.PartyScaling = parsePartyScaling(o, "party_scaling")
	r.Tower = parseTower(o, "tower", c)
	r.EventBoss = parseEventBoss(o, "event_boss", c)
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
	s := PartyScaling{HPPerMember: o.number("hp_per_member"), HastePerMember: o.number("haste_per_member"), FullParty: o.integer("full_party", 2)}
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
	if o.has("part_per_strength") {
		a.PartPerStrength = o.number("part_per_strength")
	}
	a.VitalityHP = o.optionalInteger("vitality_hp", 1)
	a.VitalityPerDefense = o.optionalInteger("vitality_per_defense", 1)
	a.SpiritSP = o.optionalInteger("spirit_sp", 1)
	a.SpiritRegen = o.optionalRatio("spirit_regen")
	a.SpiritRegenCap = o.optionalRatio("spirit_regen_cap")
	a.CriticalPerLuck = o.optionalRatio("critical_per_luck")
	a.LuckCriticalCap = o.optionalRatio("luck_critical_cap")
	a.DropPerLuck = o.optionalRatio("drop_per_luck")
	if o.has("drop_multiplier_cap") {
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
	r := CharacterRules{SkillSlots: o.integer("skill_slots", 1), StarterItems: parseStacks(o, "starter_items", c), Forging: parseForging(o), Enhance: parseEnhance(o, c), SalvageRatio: parseSalvageRatio(o)}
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
		BleedPotionHPRatio:   o.optionalRatio("bleed_potion_hp_ratio"),
	}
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
