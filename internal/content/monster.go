package content

import "slices"

// Monster 是一種怪物。
type Monster struct {
	ID         string
	Name       string
	Stats      Stats
	Weaknesses []AttackType
	Moves      []Move
	Drops      []Drop
	Rewards    Rewards
	// Phases 是 BOSS 的後續階段，HPBelow 由大到小；沒有階段的怪物為空。Moves 是第一階段。
	Phases []Phase
	// Enrage 為 nil 表示不會狂暴。
	Enrage *Enrage
	// Parts 是可破壞的部位（BOS-06）；沒有部位的怪物為空。
	Parts []Part
	// Immune 是這隻怪物不會陷入的狀態異常。
	Immune []Status
	// LastHitDrop 非 nil 時，擊倒這隻怪物的角色額外取得一件道具（BOS-08）。
	LastHitDrop *Drop
	// FleeAfter 大於 0 時，這隻怪物在戰鬥到這個 tick 仍存活就逃跑（MON-06）。
	FleeAfter int
	// Solo 非 nil 時，怪物的 HP 固定乘上 Solo.HP，隊伍人數未滿 PartyScaling.FullParty 時攻擊另外削弱（WLD-14）。
	Solo *Solo
}

// Solo 是單人出戰時怪物 HP（含部位耐久）與攻擊的倍率，大於 0、不大於 1；
// 隨人數線性回到 1。召喚的小怪沿用召喚者的倍率。
type Solo struct {
	HP     float64
	Attack float64
}

// Part 是怪物的可破壞部位：Types 屬性的命中累積部位傷害，達到 HP 即破壞。
// 破壞後 Seals 的招式不再被選用，Weaken 的招式傷害降低，Drops 加入過關的掉落。
// Summon 非 nil 時，破壞的當下召喚小怪（MON-05）。
type Part struct {
	ID     string
	Name   string
	HP     int
	Types  []AttackType
	Seals  []string
	Weaken []Weaken
	Drops  []Drop
	Summon *Summon
}

// Weaken 是部位破壞後某個招式的傷害倍率，大於 0、小於 1。
type Weaken struct {
	SkillID    string
	Multiplier float64
}

// Phase 是 BOSS 的一個後續階段：HP 降到上限的 HPBelow 倍（含）以下時換用這組招式。
type Phase struct {
	HPBelow float64 // 大於 0、小於 1
	Line    string  // 進入階段時的台詞
	Moves   []Move
}

// Enrage 是狂暴：戰鬥超過 After tick 後，怪物的傷害乘上 AttackMultiplier。
type Enrage struct {
	After            int
	AttackMultiplier float64 // 大於 1
	Line             string
}

// Rewards 是擊敗怪物固定取得的經驗與晶幣。
type Rewards struct {
	Exp   int
	Coins int
}

// Stats 是怪物的基礎數值。
type Stats struct {
	HP      int
	Attack  int
	Defense int
}

// Move 是怪物會使用的招式。
type Move struct {
	SkillID   string
	Weight    int    // AI 選招權重
	Telegraph string // 發動前顯示的預兆文字
	Heavy     bool   // 大招：前搖須為 HeavyWindupMin 到 HeavyWindupMax
	Trick     *Trick // 假動作或變招（BOS-09），nil 表示沒有
}

// Trick 是招式的花招：出招時有 Chance 的機率帶花招，在第一段判定前 Lead tick 發動。
// Into 為空是假動作（收招），否則改出 Into。
type Trick struct {
	Chance float64 // 大於 0、不超過 1
	Lead   int     // 至少 1、小於招式的前搖
	Into   string  // 這隻怪物的另一個招式
}

// Drop 是掉落表的一項。
type Drop struct {
	ItemID string
	Chance float64 // 大於 0、不超過 1
}

func parseMonster(o *object, id string, c *Content) Monster {
	m := Monster{ID: id, Name: o.str("name")}

	if s := o.object("stats"); s != nil {
		m.Stats = Stats{HP: s.integer("hp", 1), Attack: s.integer("attack", 0), Defense: s.integer("defense", 0)}
		s.done()
	}

	for _, e := range o.list("weaknesses") {
		t := e.attackType()
		if t != "" && slices.Contains(m.Weaknesses, t) {
			e.fail("重複的屬性 %q", t)
		}
		m.Weaknesses = append(m.Weaknesses, t)
	}

	moves := o.list("moves")
	if moves != nil && len(moves) == 0 {
		o.failField("moves", "至少需要一個招式")
	}
	m.Moves = parseMoves(moves, c)

	for _, e := range o.optionalList("phases") {
		p := e.object()
		if p == nil {
			continue
		}
		phase := Phase{HPBelow: p.openRatio("hp_below"), Line: p.str("line")}
		list := p.list("moves")
		if list != nil && len(list) == 0 {
			p.failField("moves", "至少需要一個招式")
		}
		phase.Moves = parseMoves(list, c)
		prev := 1.0
		if n := len(m.Phases); n > 0 {
			prev = m.Phases[n-1].HPBelow
		}
		if phase.HPBelow != 0 && phase.HPBelow >= prev {
			p.failField("hp_below", "必須小於前一階段的門檻 %v", prev)
		}
		p.done()
		m.Phases = append(m.Phases, phase)
	}
	checkTelegraphs(m, o)
	checkTricks(m, o)
	m.Immune = o.statusList("immune")
	m.Parts = parseParts(o, m, c)

	if en := o.optionalObject("enrage"); en != nil {
		m.Enrage = &Enrage{After: en.integer("after", 1), AttackMultiplier: en.multiplier("attack_multiplier"), Line: en.str("line")}
		en.done()
	}

	if r := o.object("rewards"); r != nil {
		m.Rewards = Rewards{Exp: r.integer("exp", 0), Coins: r.integer("coins", 0)}
		r.done()
	}

	m.Drops = parseDrops(o.list("drops"), c)
	if d := o.optionalObject("last_hit_drop"); d != nil {
		item := d.str("item")
		if _, ok := c.Items[item]; item != "" && !ok {
			d.failField("item", "找不到道具 %q", item)
		}
		m.LastHitDrop = &Drop{ItemID: item, Chance: d.chance("chance")}
		d.done()
	}
	if o.has("flee_after") {
		m.FleeAfter = o.integer("flee_after", 1)
	}
	if s := o.optionalObject("solo"); s != nil {
		m.Solo = &Solo{HP: parseSoloRatio(s, "hp"), Attack: parseSoloRatio(s, "attack")}
		s.done()
	}
	return m
}

// parseSoloRatio 讀取單人倍率。
func parseSoloRatio(o *object, key string) float64 {
	v := o.positive(key)
	if v > 1 {
		o.failField(key, "不可大於 1")
	}
	return v
}

// parseDrops 讀取掉落表。
func parseDrops(list []element, c *Content) []Drop {
	var drops []Drop
	for _, e := range list {
		d := e.object()
		if d == nil {
			continue
		}
		item := d.str("item")
		if _, ok := c.Items[item]; item != "" && !ok {
			d.failField("item", "找不到道具 %q", item)
		}
		drops = append(drops, Drop{ItemID: item, Chance: d.chance("chance")})
		d.done()
	}
	return drops
}

// parseParts 讀取怪物的可破壞部位，並檢查封鎖與削弱的招式屬於這隻怪物。
func parseParts(o *object, m Monster, c *Content) []Part {
	list := o.optionalList("parts")
	groups := [][]Move{m.Moves}
	for _, p := range m.Phases {
		groups = append(groups, p.Moves)
	}
	known := func(skill string) bool {
		return slices.ContainsFunc(groups, func(g []Move) bool {
			return slices.ContainsFunc(g, func(mv Move) bool { return mv.SkillID == skill })
		})
	}
	var parts []Part
	sealed := map[string]bool{}
	for _, e := range list {
		po := e.object()
		if po == nil {
			continue
		}
		part := Part{ID: po.id("id"), Name: po.str("name"), HP: po.integer("hp", 1)}
		if part.ID != "" && slices.ContainsFunc(parts, func(p Part) bool { return p.ID == part.ID }) {
			po.failField("id", "部位 ID %q 重複", part.ID)
		}
		for _, t := range po.list("types") {
			if at := t.attackType(); at != "" {
				if slices.Contains(part.Types, at) {
					t.fail("重複的屬性 %q", at)
				}
				part.Types = append(part.Types, at)
			}
		}
		if len(part.Types) == 0 {
			po.failField("types", "至少需要一種屬性")
		}
		for _, se := range po.optionalList("seals") {
			skill := se.str()
			if skill != "" && !known(skill) {
				se.fail("怪物 %q 的招式中沒有 %q", m.ID, skill)
			}
			part.Seals = append(part.Seals, skill)
			sealed[skill] = true
		}
		for _, we := range po.optionalList("weaken") {
			wo := we.object()
			if wo == nil {
				continue
			}
			w := Weaken{SkillID: wo.str("skill"), Multiplier: wo.positive("multiplier")}
			if w.SkillID != "" && !known(w.SkillID) {
				wo.failField("skill", "怪物 %q 的招式中沒有 %q", m.ID, w.SkillID)
			}
			if w.Multiplier >= 1 {
				wo.failField("multiplier", "必須小於 1")
			}
			part.Weaken = append(part.Weaken, w)
			wo.done()
		}
		if po.has("drops") {
			part.Drops = parseDrops(po.list("drops"), c)
		}
		part.Summon = parseSummon(po)
		parts = append(parts, part)
		po.done()
	}
	// 全部部位破壞後，每個招式組仍要有可用的招式，否則怪物會無招可出。
	for _, g := range groups {
		if len(g) > 0 && !slices.ContainsFunc(g, func(mv Move) bool { return !sealed[mv.SkillID] }) {
			o.failField("parts", "全部部位破壞後，有招式組沒有可用的招式")
			break
		}
	}
	return parts
}

// parseMoves 讀取一組招式。
func parseMoves(list []element, c *Content) []Move {
	var moves []Move
	for _, e := range list {
		mo := e.object()
		if mo == nil {
			continue
		}
		skill := mo.str("skill")
		def, known := c.Skills[skill]
		if skill != "" && !known {
			mo.failField("skill", "找不到招式 %q", skill)
		}
		if skill != "" && slices.ContainsFunc(moves, func(prev Move) bool { return prev.SkillID == skill }) {
			mo.failField("skill", "重複的招式 %q", skill)
		}
		move := Move{SkillID: skill, Weight: mo.integer("weight", 1), Telegraph: mo.str("telegraph"), Heavy: mo.optionalBoolean("heavy")}
		if move.Heavy && known && (def.Windup < HeavyWindupMin || def.Windup > HeavyWindupMax) {
			mo.failField("heavy", "大招 %q 的前搖是 %d tick，必須介於 %d 與 %d", skill, def.Windup, HeavyWindupMin, HeavyWindupMax)
		}
		if t := mo.optionalObject("trick"); t != nil {
			move.Trick = &Trick{Chance: t.chance("chance"), Lead: t.integer("lead", 1)}
			if t.has("into") {
				move.Trick.Into = t.str("into")
				if move.Trick.Into == skill {
					t.failField("into", "必須是另一個招式")
				}
			}
			if known && move.Trick.Lead >= def.Windup {
				t.failField("lead", "必須小於招式 %q 的前搖 %d tick", skill, def.Windup)
			}
			t.done()
		}
		moves = append(moves, move)
		mo.done()
	}
	return moves
}

// checkTelegraphs 確認同一招式在各階段的預兆文字與大招標記一致：引擎每個招式只有一份預兆。
func checkTelegraphs(m Monster, o *object) {
	first := map[string]Move{}
	groups := [][]Move{m.Moves}
	for _, p := range m.Phases {
		groups = append(groups, p.Moves)
	}
	for _, g := range groups {
		for _, mv := range g {
			if prev, ok := first[mv.SkillID]; ok && (prev.Telegraph != mv.Telegraph || prev.Heavy != mv.Heavy) {
				o.child("phases", o.fields["phases"]).fail("招式 %q 在各階段的預兆文字與 heavy 必須相同", mv.SkillID)
			}
		}
		for _, mv := range g {
			if _, ok := first[mv.SkillID]; !ok {
				first[mv.SkillID] = mv
			}
		}
	}
}

// checkTricks 確認變招的目標是這隻怪物任一招式組裡的招式，引擎才拿得到它的預兆。
func checkTricks(m Monster, o *object) {
	groups := [][]Move{m.Moves}
	for _, p := range m.Phases {
		groups = append(groups, p.Moves)
	}
	all := slices.Concat(groups...)
	for _, mv := range all {
		if t := mv.Trick; t != nil && t.Into != "" && !slices.ContainsFunc(all, func(other Move) bool { return other.SkillID == t.Into }) {
			o.failField("moves", "招式 %q 的變招目標 %q 不是怪物 %q 的招式", mv.SkillID, t.Into, m.ID)
		}
	}
}
