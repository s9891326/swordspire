package battle

import (
	"slices"

	"github.com/s9891326/swordspire/internal/narrate"
)

// 房間送出的訊息種類。
const (
	TypeSnapshot     = "battle.snapshot"  // 完整狀態，進場與切換風格時
	TypeEvents       = "battle.events"    // 有變化的 tick
	TypeIntermission = "run.intermission" // 進入整備點時的收穫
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
	You    string        `json:"you"`    // 觀看者自己的角色 ID
	Update
}

// Update 是某個 tick 的狀態。在 battle.events 中 Lines 只含這個 tick 新增的戰報。
type Update struct {
	// Phase 是房間階段：fight（關卡進行中）、rest（整備點）、over（這趟結束）。
	Phase   string `json:"phase"`
	Floor   int    `json:"floor"` // 目前的關（全塔序號）
	Tick    int    `json:"tick"`
	Ended   bool   `json:"ended"`   // 這趟結束（回城或全滅）
	Victory bool   `json:"victory"` // 只在 Ended 時有意義：true 是回城（含撤退），false 是全滅
	// Retreat 是這趟以撤退結束的原因（RetreatOrder、RetreatTimeout、RetreatDeserted）；其他結束方式省略。
	Retreat string `json:"retreat,omitempty"`
	// Advancing 表示連續推進進行中（Phase 是 fight），客戶端不為途中的開打播音效（UI-14）。
	Advancing bool      `json:"advancing,omitempty"`
	Fighters  []Fighter `json:"fighters"`
	Lines     []Line    `json:"lines"`
	// Settlement 是觀看者自己角色的結算，分出勝負後附上。
	Settlement *Settlement `json:"settlement,omitempty"`
	// Stats 是全隊整趟的戰後統計，這趟結束後附上。
	Stats []Stat `json:"stats,omitempty"`
}

// Stat 是一位角色整趟的戰鬥統計（PTY-11）。
type Stat struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Damage   int    `json:"damage"`
	Parries  int    `json:"parries"`
	Taken    int    `json:"taken"`
	Switches int    `json:"switches"`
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
	Unlocked     []string   `json:"unlocked"`         // 這次解鎖的劍技名稱
	Broken       []string   `json:"broken,omitempty"` // 這次碎裂的武器名稱
	// 全滅時失去的本趟晶幣與素材。
	LostCoins int        `json:"lost_coins,omitempty"`
	LostItems []ItemGain `json:"lost_items,omitempty"`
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
	// PhaseEnd 是破綻或暈眩結束的 tick；其他階段省略。
	PhaseEnd int    `json:"phase_end,omitempty"`
	Mode     string `json:"mode,omitempty"` // 怪物沒有戰鬥模式
	// Statuses 是目前的狀態異常名稱；沒有時省略。
	Statuses []string `json:"statuses,omitempty"`
	Act      *Act     `json:"action,omitempty"` // 只在攻擊的前搖與判定中
	// Parts 是怪物可破壞的部位；沒有部位時省略。
	Parts []Part `json:"parts,omitempty"`
	// Strike 是怪物在這一關最近一次有判定結果的攻擊；玩家角色與還沒出手的怪物省略。
	Strike *Strike `json:"strike,omitempty"`
	// Weapon 是玩家角色的主手武器與耐久；沒有耐久資料的角色與怪物省略。
	Weapon *WeaponView `json:"weapon,omitempty"`
	// Level 是玩家角色的等級；沒有資料的角色與怪物省略。
	Level int `json:"level,omitempty"`
}

// Strike 是一次攻擊到目前為止的判定結果。
type Strike struct {
	Name     string `json:"name"`
	TargetID string `json:"target_id,omitempty"` // 打到多名目標時為空
	Damage   int    `json:"damage"`              // 各段、各目標的傷害合計
	// Outcome 是 hit、parried 或 dodged；只要有一段命中就是 hit。
	Outcome string `json:"outcome"`
}

// Part 是怪物部位的耐久。
type Part struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	HP     int    `json:"hp"` // 破壞後為 0
	MaxHP  int    `json:"max_hp"`
	Broken bool   `json:"broken"`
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
	// Tags 是結構化標記，客戶端據此篩選重點與分隔關卡。
	Tags []narrate.Tag `json:"tags,omitempty"`
	// DamageAt 與 DamageLen 是傷害數字在 Text 中的位置（UTF-16 碼元）。
	DamageAt  int `json:"damage_at,omitempty"`
	DamageLen int `json:"damage_len,omitempty"`
	// MoveID 是這行提到的招式；MoveAt 與 MoveLen 是招式名稱各次出現的位置與長度（UTF-16 碼元）。
	MoveID  string `json:"move_id,omitempty"`
	MoveAt  []int  `json:"move_at,omitempty"`
	MoveLen int    `json:"move_len,omitempty"`
	// Effect 是這行在參戰者卡片上浮出的效果（傷害、回復、招架、迴避）；沒有時省略。
	Effect *Effect `json:"effect,omitempty"`
}

// Effect 是參戰者卡片上的效果；Amount 是傷害或回復量，招架與迴避省略。
type Effect struct {
	TargetID string             `json:"target_id"`
	Kind     narrate.EffectKind `json:"kind"`
	Amount   int                `json:"amount,omitempty"`
}

// Intermission 是進入整備點時送給觀看者的內容；Haul 與 Gained 都是觀看者自己的。
type Intermission struct {
	Cleared int `json:"cleared"` // 剛打完的關（全塔序號）
	Next    int `json:"next"`    // 繼續時的關；0 代表已到本層最後一關，只能回城
	// ContinueAt 是隊長可以按繼續的 tick（與 battle.events 的 tick 同一時鐘）。
	ContinueAt int         `json:"continue_at"`
	Gained     *Settlement `json:"gained,omitempty"` // 這一關入帳的經驗等；沒有保存函式時省略
	Haul       Haul        `json:"haul"`
	// Event 是進這個整備點前遇到的關卡間事件，沒有時省略。
	Event *StageEvent `json:"event,omitempty"`
	// Potions 是觀看者目前剩下的回復藥水。喝藥之後整備點訊息會重送。
	Potions int `json:"potions"`
	// Upcoming 是下一關的資訊；已到本層最後一關時省略。
	Upcoming *StagePreview `json:"upcoming,omitempty"`
	// Opened 是觀看者剛開放的新層第 1 關，沒有時省略。
	Opened *StagePreview `json:"opened,omitempty"`
	// Advance 是停在這個整備點的連續推進彙總；此時 Gained 是推進期間的合計。
	Advance *AdvanceSummary `json:"advance,omitempty"`
	// Gear 是觀看者的主手、副手與背包裡可換的武器；沒有裝備資料時省略。
	Gear *GearView `json:"gear,omitempty"`
}

// AdvanceSummary 是一次連續推進的結果，晶幣與道具是期間增加的本趟收穫。
type AdvanceSummary struct {
	Stages int        `json:"stages"` // 通過的關數
	Reason string     `json:"reason"` // 停下原因：done、boss、top、low_hp、timeout
	Coins  int        `json:"coins"`
	Items  []ItemGain `json:"items"`
}

// StageEvent 是關卡間事件對觀看者自己的影響。
type StageEvent struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // chest、spring、trap
	Line string `json:"line"`
	// Coins 與 Items 是寶箱放進本趟收穫的內容。
	Coins int        `json:"coins"`
	Items []ItemGain `json:"items"`
	// HP 與 SP 是實際的變化量，陷阱的 HP 是負值。
	HP int `json:"hp"`
	SP int `json:"sp"`
}

// Haul 是本趟尚未帶回城鎮的收穫。
type Haul struct {
	Coins int        `json:"coins"`
	Items []ItemGain `json:"items"`
}

// merge 把一次保存的結算併入整趟的結算。
func (s *Settlement) merge(add Settlement) {
	s.Saved = s.Saved && add.Saved
	s.Exp += add.Exp
	s.Coins += add.Coins
	s.Proficiency += add.Proficiency
	if add.Level > 0 {
		s.Level = add.Level
	}
	s.LevelsGained += add.LevelsGained
	s.PointsGained += add.PointsGained
	s.Items = mergeGains(s.Items, add.Items)
	s.Used = mergeGains(s.Used, add.Used)
	s.Unlocked = append(s.Unlocked, add.Unlocked...)
	s.Broken = append(s.Broken, add.Broken...)
}

// mergeGains 依名稱合併數量，保持第一次出現的順序。
func mergeGains(have, add []ItemGain) []ItemGain {
	for _, g := range add {
		if i := slices.IndexFunc(have, func(h ItemGain) bool { return h.Name == g.Name }); i >= 0 {
			have[i].Quantity += g.Quantity
		} else {
			have = append(have, g)
		}
	}
	return have
}
