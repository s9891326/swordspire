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
	Rules    CombatRules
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

	dirNarration = "narration"
)

var dirs = []string{dirSkills, dirItems, dirMonsters, dirWeapons, dirRules, dirNarration}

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
	l.each(dirWeapons, func(o *object, id string) {
		c.Weapons[id] = parseWeapon(o, id, c)
	})
	l.checkEquipmentWeapons(c)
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
	for _, e := range moves {
		mo := e.object()
		if mo == nil {
			continue
		}
		skill := mo.str("skill")
		if _, ok := c.Skills[skill]; skill != "" && !ok {
			mo.failField("skill", "找不到招式 %q", skill)
		}
		if skill != "" && slices.ContainsFunc(m.Moves, func(prev Move) bool { return prev.SkillID == skill }) {
			mo.failField("skill", "重複的招式 %q", skill)
		}
		m.Moves = append(m.Moves, Move{SkillID: skill, Weight: mo.integer("weight", 1), Telegraph: mo.str("telegraph")})
		mo.done()
	}

	if r := o.object("rewards"); r != nil {
		m.Rewards = Rewards{Exp: r.integer("exp", 0), Coins: r.integer("coins", 0)}
		r.done()
	}

	for _, e := range o.list("drops") {
		d := e.object()
		if d == nil {
			continue
		}
		item := d.str("item")
		if _, ok := c.Items[item]; item != "" && !ok {
			d.failField("item", "找不到道具 %q", item)
		}
		m.Drops = append(m.Drops, Drop{ItemID: item, Chance: d.chance("chance")})
		d.done()
	}
	return m
}

type loader struct {
	fsys    fs.FS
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
