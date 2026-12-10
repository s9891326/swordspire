// Package content 讀取並驗證 YAML 遊戲內容。
package content

// AttackType 是攻擊屬性。
type AttackType string

const (
	Slash  AttackType = "slash"  // 斬
	Pierce AttackType = "pierce" // 突
	Blunt  AttackType = "blunt"  // 打
)

var attackTypes = []AttackType{Slash, Pierce, Blunt}

// 大招（heavy）的前搖範圍，單位是 tick：2 到 4 秒。
const (
	HeavyWindupMin = 20
	HeavyWindupMax = 40
)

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
	// Achievements 依檔案中的順序列出成就（WLD-08）。
	Achievements []Achievement
	Rules        CombatRules
	// Character 是角色成長數值。
	Character CharacterRules
	Styles    map[string]Style
}
