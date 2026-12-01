package battle

import "github.com/s9891326/swordspire/internal/narrate"

// 房間送出的訊息種類。
const (
	TypeSnapshot = "battle.snapshot" // 完整狀態，進場與切換風格時
	TypeEvents   = "battle.events"   // 有變化的 tick
)

// Message 是房間送給訂閱者的一則訊息；Data 是 Snapshot 或 Update。
type Message struct {
	Type string
	Data any
}

// Snapshot 是戰鬥的完整狀態與目前為止的所有戰報。
type Snapshot struct {
	Style  string        `json:"style"`
	Styles []StyleOption `json:"styles"` // 可選的風格
	Floor  int           `json:"floor"`
	You    string        `json:"you"` // 觀看者自己的角色 ID
	Update
}

// Update 是某個 tick 的狀態。在 battle.events 中 Lines 只含這個 tick 新增的戰報。
type Update struct {
	Tick     int       `json:"tick"`
	Ended    bool      `json:"ended"`
	Victory  bool      `json:"victory"` // 只在 Ended 時有意義
	Fighters []Fighter `json:"fighters"`
	Lines    []Line    `json:"lines"`
	// Settlement 是觀看者自己角色的結算，分出勝負後附上。
	Settlement *Settlement `json:"settlement,omitempty"`
}

// Settlement 是戰鬥結束後角色取得與變化的內容。
type Settlement struct {
	Saved        bool       `json:"saved"` // false 代表保存失敗，其他欄位沒有意義
	Exp          int        `json:"exp"`
	Coins        int        `json:"coins"`
	Items        []ItemGain `json:"items"`
	Used         []ItemGain `json:"used"`        // 這場消耗的道具
	Proficiency  int        `json:"proficiency"` // 這場增加的熟練度
	Level        int        `json:"level"`       // 結算後的等級
	LevelsGained int        `json:"levels_gained"`
	PointsGained int        `json:"points_gained"`
	Unlocked     []string   `json:"unlocked"` // 這次解鎖的劍技名稱
}

// ItemGain 是取得的一種道具。
type ItemGain struct {
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
}

// StyleOption 是一種戰報風格。
type StyleOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Fighter 是參戰者目前的狀態。
type Fighter struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Team  string `json:"team"`
	HP    int    `json:"hp"`
	MaxHP int    `json:"max_hp"`
	SP    int    `json:"sp"`
	MaxSP int    `json:"max_sp"`
	Phase string `json:"phase"`
	Mode  string `json:"mode,omitempty"`   // 怪物沒有戰鬥模式
	Act   *Act   `json:"action,omitempty"` // 只在攻擊的前搖與判定中
}

// Act 是參戰者進行中的攻擊。
type Act struct {
	SkillID    string `json:"skill_id,omitempty"` // 普通攻擊為空
	Name       string `json:"name"`
	Telegraph  string `json:"telegraph,omitempty"`
	TargetID   string `json:"target_id,omitempty"` // 範圍攻擊為空
	ImpactTick int    `json:"impact_tick"`         // 下一段判定的 tick
}

// Line 是一行戰報。
type Line struct {
	Seq      int              `json:"seq"`
	Tick     int              `json:"tick"`
	Category narrate.Category `json:"category"`
	Text     string           `json:"text"`
}
