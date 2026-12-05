// Package content 讀取並驗證 YAML 遊戲內容。
package content

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// AttackType 是攻擊屬性。
type AttackType string

const (
	Slash  AttackType = "slash"  // 斬
	Pierce AttackType = "pierce" // 突
	Blunt  AttackType = "blunt"  // 打
)

var attackTypes = []AttackType{Slash, Pierce, Blunt}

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
	// Solo 非 nil 時，隊伍人數未滿 PartyScaling.FullParty 的怪物另外削弱（WLD-14）。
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

// 大招（heavy）的前搖範圍，單位是 tick：2 到 4 秒。
const (
	HeavyWindupMin = 20
	HeavyWindupMax = 40
)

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
}

// Drop 是掉落表的一項。
type Drop struct {
	ItemID string
	Chance float64 // 大於 0、不超過 1
}

// Content 是通過驗證的全部遊戲內容，以 ID 索引。
type Content struct {
	Skills   map[string]Skill
	Items    map[string]Item
	Monsters map[string]Monster
	Weapons  map[string]Weapon
	// Recipes 是製作配方；recipes 目錄可以省略。
	Recipes map[string]Recipe
	// Events 是關卡間事件（WLD-04）；Quests 依檔案中的順序列出任務（WLD-05）。
	Events map[string]StageEvent
	Quests []Quest
	Rules  CombatRules
	// Character 是角色成長數值。
	Character CharacterRules
	Styles    map[string]Style
}

// 內容目錄下的分類，每類是一個子目錄。
const (
	dirSkills   = "skills"
	dirItems    = "items"
	dirMonsters = "monsters"
	dirWeapons  = "weapons"
	dirRules    = "rules"
	dirRecipes  = "recipes"
	dirEvents   = "events"
	dirQuests   = "quests"

	dirNarration = "narration"
)

var dirs = []string{dirSkills, dirItems, dirMonsters, dirWeapons, dirRules, dirRecipes, dirEvents, dirQuests, dirNarration}

// Load 讀取 fsys 根目錄下各分類子目錄的內容，每個 YAML 檔是一個清單。
// 回傳的錯誤包含所有找到的問題，各自標示檔案、行號與欄位。
func Load(fsys fs.FS) (*Content, error) {
	l := &loader{fsys: fsys, defined: map[string]string{}}
	l.checkRoot()

	c := &Content{
		Skills:   map[string]Skill{},
		Items:    map[string]Item{},
		Monsters: map[string]Monster{},
		Weapons:  map[string]Weapon{},
		Recipes:  map[string]Recipe{},
		Events:   map[string]StageEvent{},
		Styles:   map[string]Style{},
	}
	// 武器參照招式、怪物參照招式與道具，所以被參照的分類要先讀。
	l.each(dirSkills, func(o *object, id string) {
		c.Skills[id] = parseSkill(o, id)
	})
	l.each(dirItems, func(o *object, id string) {
		c.Items[id] = parseItem(o, id)
	})
	l.each(dirMonsters, func(o *object, id string) {
		c.Monsters[id] = parseMonster(o, id, c)
	})
	for _, check := range l.late {
		check(c)
	}
	l.each(dirWeapons, func(o *object, id string) {
		c.Weapons[id] = parseWeapon(o, id, c)
	})
	l.checkEquipmentWeapons(c)
	if _, err := fs.Stat(fsys, dirRecipes); err == nil {
		l.each(dirRecipes, func(o *object, id string) {
			c.Recipes[id] = parseRecipe(o, id, c)
		})
	}
	if _, err := fs.Stat(fsys, dirEvents); err == nil {
		l.each(dirEvents, func(o *object, id string) {
			c.Events[id] = parseStageEvent(o, id, c)
		})
	}
	if _, err := fs.Stat(fsys, dirQuests); err == nil {
		l.each(dirQuests, func(o *object, id string) {
			c.Quests = append(c.Quests, parseQuest(o, id, c))
		})
	}
	hasRules, hasCharacter := false, false
	l.each(dirRules, func(o *object, id string) {
		switch id {
		case combatRulesID:
			hasRules = true
			c.Rules = parseCombatRules(o, c)
		case characterRulesID:
			hasCharacter = true
			c.Character = parseCharacterRules(o, c)
		case "": // ID 本身的錯誤已回報
		default:
			o.failField("id", "未知的規則 %q（只接受 %s、%s）", id, combatRulesID, characterRulesID)
		}
	})
	l.each(dirNarration, func(o *object, id string) {
		c.Styles[id] = parseStyle(o, id)
	})
	for _, id := range []string{StyleMixed, StyleBrief} {
		if _, ok := c.Styles[id]; !ok {
			l.errs = append(l.errs, fmt.Errorf("%s: 缺少 ID 為 %q 的戰報風格", dirNarration, id))
		}
	}
	if !hasRules {
		l.errs = append(l.errs, fmt.Errorf("%s: 缺少 ID 為 %q 的戰鬥數值", dirRules, combatRulesID))
	}

	if !hasCharacter {
		l.errs = append(l.errs, fmt.Errorf("%s: 缺少 ID 為 %q 的角色數值", dirRules, characterRulesID))
	}

	if len(l.errs) > 0 {
		return nil, errors.Join(l.errs...)
	}
	return c, nil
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
		if _, ok := po.fields["drops"]; ok {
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

type loader struct {
	fsys fs.FS
	// late 是等所有怪物讀完才能檢查的項目，例如參照尚未讀到的怪物。
	late    []func(c *Content)
	errs    []error
	defined map[string]string // "分類/ID" → 定義位置
}

// checkEquipmentWeapons 檢查手持裝備參照的武器；道具比武器先讀，所以事後檢查。
func (l *loader) checkEquipmentWeapons(c *Content) {
	for _, id := range slices.Sorted(maps.Keys(c.Items)) {
		e := c.Items[id].Equipment
		if e == nil || e.WeaponID == "" {
			continue
		}
		if _, ok := c.Weapons[e.WeaponID]; !ok {
			l.errs = append(l.errs, fmt.Errorf("%s: 道具 %q 的 equipment.weapon: 找不到武器 %q", l.defined[dirItems+"/"+id], id, e.WeaponID))
		}
	}
}

// checkRoot 拒絕未知的項目，避免目錄名稱打錯時內容被默默忽略。
func (l *loader) checkRoot() {
	entries, err := fs.ReadDir(l.fsys, ".")
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("讀取內容目錄: %w", err))
		return
	}
	for _, e := range entries {
		switch name := e.Name(); {
		case strings.HasPrefix(name, "."):
		case e.IsDir() && slices.Contains(dirs, name):
		default:
			l.errs = append(l.errs, fmt.Errorf("%s: 未知的項目（只接受目錄 %s）", name, strings.Join(dirs, "、")))
		}
	}
}

// each 讀取 dir 下所有 YAML 檔，對每個具有合法且未重複 ID 的定義呼叫 parse。
func (l *loader) each(dir string, parse func(o *object, id string)) {
	err := fs.WalkDir(l.fsys, dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name != dir && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if ext := path.Ext(name); ext != ".yaml" && ext != ".yml" {
			l.errs = append(l.errs, fmt.Errorf("%s: 副檔名必須是 .yaml 或 .yml", name))
			return nil
		}
		for _, e := range l.readList(name) {
			o := e.object()
			if o == nil {
				continue
			}
			id := o.id("id")
			if id != "" {
				key := dir + "/" + id
				if prev, ok := l.defined[key]; ok {
					o.failField("id", "ID %q 重複，已定義於 %s", id, prev)
					id = ""
				} else {
					l.defined[key] = fmt.Sprintf("%s:%d", name, o.node.Line)
				}
			}
			// ID 有問題時仍解析其他欄位，一次回報所有錯誤。
			parse(o, id)
			o.done()
		}
		return nil
	})
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("讀取目錄 %s: %w", dir, err))
	}
}

// readList 讀取一個內容檔，檔案必須是單一 YAML 文件且最外層是非空清單。
func (l *loader) readList(name string) []element {
	data, err := fs.ReadFile(l.fsys, name)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("讀取 %s: %w", name, err))
		return nil
	}

	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc, extra yaml.Node
	if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
		l.errs = append(l.errs, fmt.Errorf("%s: 檔案沒有內容", name))
		return nil
	} else if err != nil {
		l.errs = append(l.errs, fmt.Errorf("%s: YAML 語法錯誤: %w", name, err))
		return nil
	}
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			l.errs = append(l.errs, fmt.Errorf("%s: YAML 語法錯誤: %w", name, err))
		} else {
			l.errs = append(l.errs, fmt.Errorf("%s:%d: 一個檔案只能有一份 YAML 文件", name, extra.Line))
		}
		return nil
	}

	root := element{l: l, file: name, node: doc.Content[0]}
	items := root.list()
	if items != nil && len(items) == 0 {
		root.fail("清單是空的")
	}
	return items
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
