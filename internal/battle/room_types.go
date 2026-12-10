package battle

import (
	"context"

	"time"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/narrate"
)

// Phase 是房間目前所處的階段。
type Phase string

// Hero 是進場的玩家角色。
type Hero struct {
	Name     string
	Level    int // 等級，供整備點顯示；0 代表不顯示
	WeaponID string
	HP       int
	SP       int
	Attack   int // 武器攻擊力
	Strength int
	Agility  int
	Spirit   int // 提高 SP 回復量
	Luck     int // 提高暴擊率與自己的掉落機率
	Defense  int
	Effects  content.Effects // 飾品特效，已合併
	SkillIDs []string        // 可使用的劍技，需屬於這把武器
	Mode     combat.Mode     // 出發時選擇的戰鬥模式，空值是自動戰鬥
	Layers   int             // 出發時已開放的層數，未設定視為 1
	Refill   int             // 出發時的自動補給門檻（HP 百分比），0 是關閉
	Items    map[string]int  // 帶進戰鬥的道具 ID → 數量；戰鬥中用不到的道具忽略
	Settle   Settle          // nil 時不保存這位角色的結果
	// Weapon 是主手武器的耐久與它提供的能力值（CRF-10）；nil 代表這把武器沒有耐久。
	// WeaponID 為空代表主手空著，以拳頭出戰（CBT-23），此時 Weapon 為 nil。
	Weapon  *HeroWeapon
	OffHand string // 副手名稱，供整備點顯示；沒有副手時為空
	// Spares 是背包裡可在整備點換上的主手武器與副手（WLD-15）。
	Spares []Spare
	// Equip 在整備點更換主手武器或副手（slot 為 main_hand 或 off_hand），回傳換裝後的設定；
	// 只取用裝備相關的欄位。被拒絕時回傳 *EquipError。nil 代表不能換裝。
	Equip func(ctx context.Context, equipmentID int64, slot string) (Hero, error)
	// Abandon 在角色超過重連時限時由房間 goroutine 呼叫，不可呼叫這個房間的方法；可為 nil。
	Abandon func()
}

// Result 是角色這一關或這趟結束時要保存的內容。
type Result struct {
	Victory bool
	Reward  combat.Reward // 要入帳的經驗、晶幣與掉落
	Hits    int           // 角色命中的段數，用於武器熟練度
	Wiped   bool          // 這一關全滅
	// Unlocks 是這一關擊敗樓層 BOSS 而解鎖的起始關（全塔序號）。
	Unlocks []int
	Used    map[string]int // 消耗掉的道具 ID → 數量，勝敗都要扣除
	Cleared int            // 這次通過的關（全塔序號）；0 代表沒有通過關卡（全滅或回城）
	Kills   map[string]int // 這一關過關時擊倒的敵人：怪物 ID → 數量，不含召喚的小怪
	Tally   combat.Tally   // 這一關的戰鬥統計
	// EventKill 表示擊倒了限時活動魔王，保存時判斷是否為今天第一次。
	EventKill bool
	// WeaponID 是出戰的武器種類，徒手出戰時為空；EquipmentID 是主手武器的裝備編號，沒有耐久時為 0。
	WeaponID    string
	EquipmentID int64
	// Wear 是主手武器消耗的耐久；Broken 表示武器已碎裂，永久消失。
	Wear   int
	Broken bool
}

func (r Result) empty() bool {
	return r.Reward.Exp == 0 && r.Reward.Coins == 0 && len(r.Reward.Items) == 0 && r.Hits == 0 && len(r.Used) == 0 && len(r.Unlocks) == 0 && r.Cleared == 0 && !r.EventKill && len(r.Kills) == 0 && r.Tally == (combat.Tally{}) && r.Wear == 0 && !r.Broken
}

// Settle 保存一位角色的結果並回報變化。每次保存（過關、回城、全滅）每位角色最多呼叫一次；
// 不同角色的呼叫會同時進行。
type Settle func(ctx context.Context, r Result) (Settlement, error)

// Option 調整房間的設定。
type Option func(*Room)

// WithFloor 設定起始關（全塔序號，見 content.Tower），預設是第 1 關。
func WithFloor(floor int) Option {
	return func(r *Room) { r.floor = max(1, floor) }
}

// WithEventBoss 讓這趟改為挑戰限時活動魔王（MON-07）：只打一關，打完即結束。
// 活動期間的判斷由呼叫端負責。
func WithEventBoss() Option {
	return func(r *Room) { r.floor = content.EventFloor }
}

// WithInstant 讓每一關在開始時立即打完，只送出結果；不設定時戰鬥依 tick 逐步進行。
func WithInstant() Option {
	return func(r *Room) { r.limit = instantTicks }
}

// RunLog 是一趟爬塔結束時的紀錄（WLD-16），供排行榜；關都是全塔序號。
type RunLog struct {
	Start   int  // 起始關
	Best    int  // 這一趟通過的最高關，0 代表一關都沒通過
	End     int  // 全滅時是倒下的關，回城時同 Best
	Wiped   bool // 全滅
	Members []RunMember
}

// RunMember 是一位隊員與他結束當下的主手武器，依進場順序。
type RunMember struct {
	Name   string
	Weapon string // 武器名稱；碎裂或徒手時是拳頭
	Kind   string // 武器種類，徒手時為空
}

// WithRunLog 讓房間在一趟結束、結算完成後以 log 回報這一趟（限時活動挑戰不回報）。
// log 由房間 goroutine 呼叫，不可呼叫這個房間的方法。
func WithRunLog(log func(ctx context.Context, run RunLog)) Option {
	return func(r *Room) { r.runLog = log }
}

// Observer 接收房間的執行指標，需可由多個房間同時呼叫。
type Observer interface {
	// ObserveTick 記錄一個戰鬥 tick 的處理時間（引擎、事件處理與廣播），不含結算存檔。
	ObserveTick(d time.Duration)
}

// WithObserver 讓房間回報執行指標。
func WithObserver(o Observer) Option {
	return func(r *Room) { r.observer = o }
}

// Subscriber 接收房間的訊息。
type Subscriber struct {
	ch     chan Message
	player string // 觀看者的角色 ID
	// 以下只由房間 goroutine 使用（Run 之前由 Subscribe 設定）。
	narrator *narrate.Narrator
}

// Messages 依序回傳房間的訊息。取消訂閱、跟不上進度或房間關閉時 channel 會關閉。
func (s *Subscriber) Messages() <-chan Message { return s.ch }

func newSubscriber(player string) *Subscriber {
	return &Subscriber{ch: make(chan Message, subscriberBuffer), player: player}
}

// Player 回傳觀看者的角色 ID。
func (s *Subscriber) Player() string { return s.player }

// WithBossClear 讓房間在通過 BOSS 關、結算完成後回報關卡（全塔序號）與全隊（WLD-08 首殺紀錄）。
// log 由房間 goroutine 呼叫，不可呼叫這個房間的方法。
func WithBossClear(log func(ctx context.Context, floor int, members []RunMember)) Option {
	return func(r *Room) { r.bossClear = log }
}
