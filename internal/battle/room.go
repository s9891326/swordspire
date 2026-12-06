// Package battle 是戰鬥房間：一個房間一趟爬塔，由房間 goroutine 推進與廣播。
// 每打完一關進入整備點，由隊長決定繼續或回城；所有訂閱者依相同順序收到相同的事件。
package battle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"reflect"

	"math/rand/v2"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/narrate"
)

// TickInterval 是正式環境中一個 tick 的時間。
const TickInterval = 100 * time.Millisecond

// settleTimeout 是戰鬥結束時保存結果的時限。
const settleTimeout = 5 * time.Second

const (
	playerTeam  = "players"
	monsterTeam = "monsters"
	// subscriberBuffer 是訂閱者可累積未讀的訊息數，超過即視為過慢。
	subscriberBuffer = 64
)

// monsterID 是這一關第 i 隻敵人（從 0 起算）在戰鬥中的 ID。
func monsterID(i int) string { return "m" + strconv.Itoa(i+1) }

// Phase 是房間目前所處的階段。
type Phase string

// 房間的階段：戰鬥 → 整備點 → 戰鬥……，直到回城或全滅。
const (
	PhaseFight Phase = "fight" // 關卡進行中
	PhaseRest  Phase = "rest"  // 整備點
	PhaseOver  Phase = "over"  // 這趟爬塔結束，已結算
)

var (
	// ErrClosed 表示房間已關閉。
	ErrClosed = errors.New("戰鬥房間已關閉")
	// ErrGone 表示角色無法接回這場戰鬥。
	ErrGone = errors.New("無法接回這場戰鬥")
	// ErrUnknownWeapon 表示沒有這種武器。
	ErrUnknownWeapon = errors.New("未知的武器")
	// ErrNoFloor 表示塔裡沒有這一關。
	ErrNoFloor = errors.New("這一關尚未開放")
	// ErrTopFloor 表示已經是本層最後一關，只能回城。
	ErrTopFloor = errors.New("已到本層最後一關，請回城")
	// ErrNotResting 表示房間不在整備點。
	ErrNotResting = errors.New("目前不在整備點")
	// ErrTooSoon 表示整備點停留的時間還不夠按繼續。
	ErrTooSoon = errors.New("剛進入整備點，請稍候")
	// ErrBadMode 表示沒有這種戰鬥模式。
	ErrBadMode = errors.New("未知的戰鬥模式")
	// ErrNoAttacker 表示改完之後沒有人使用自動戰鬥。
	ErrNoAttacker = errors.New("至少要有一人使用自動戰鬥")
	// ErrNoPlayer 表示房間沒有這位角色。
	ErrNoPlayer = errors.New("房間沒有這位角色")
	// ErrFullHP 表示 HP 已滿，不需要喝藥。
	ErrFullHP = errors.New("HP 已滿")
	// ErrNoPotion 表示沒有回復藥水。
	ErrNoPotion = errors.New("沒有回復藥水")
	// ErrPotionChanged 表示指令依據的藥水數量已過時，多半是重送。
	ErrPotionChanged = errors.New("藥水數量已改變，請再試一次")
	// ErrBadRefill 表示沒有這種自動補給門檻。
	ErrBadRefill = errors.New("未知的自動補給門檻")
)

// PlayerID 是第 i 位角色（從 0 起算）在戰鬥中的 ID。
func PlayerID(i int) string { return "p" + strconv.Itoa(i+1) }

// Hero 是進場的玩家角色。
type Hero struct {
	Name     string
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

// instantTicks 是瞬間結算一關最多推進的 tick 數（約 20 分鐘的戰鬥）。
// 超過仍未分出勝負時，剩下的部分照一般節奏進行。
const instantTicks = 12000

// WithInstant 讓每一關在開始時立即打完，只送出結果；不設定時戰鬥依 tick 逐步進行。
func WithInstant() Option {
	return func(r *Room) { r.limit = instantTicks }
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

// Room 是一趟爬塔的房間。戰鬥狀態只由 Run 的 goroutine 讀寫，
// 其他方法透過 channel 把指令傳給它。
type Room struct {
	content  *content.Content
	actors   map[string]narrate.Actor
	players  []string          // 角色 ID，依進場順序
	base     []combat.Fighter  // 角色的基本設定，每關從這裡建立
	heroes   []Hero            // 角色目前的設定，與 players 同順序；換裝與武器碎裂時更新
	dur      map[string]int    // 角色 ID → 主手武器目前的耐久（上次結算後）
	broke    map[string]bool   // 角色 ID → 剛打完的這一關武器碎裂了
	settles  map[string]Settle // 角色 ID → 結算函式
	abandons map[string]func() // 角色 ID → 超過重連時限時的通知
	rng      *rand.Rand        // 只由 Run 的 goroutine 使用

	commands chan func()
	over     chan struct{} // 這趟結束且結算完成時關閉
	done     chan struct{} // Run 結束時關閉

	// 以下只由 Run 的 goroutine 使用（New 建立第一關時除外）。
	phase     Phase
	floor     int               // 目前的關（全塔序號）
	opponents []content.Monster // 這一關的敵人，進場順序
	battle    *combat.Battle
	fighters  []combat.Fighter // 這一關的參戰者，進場順序
	clock     combat.Tick      // 房間累計的 tick，戰鬥與整備點都計
	offset    combat.Tick      // 這一關開始時的 clock
	restFor   int              // 在整備點停留的 tick 數
	returned  bool             // 這趟是回城而不是全滅
	chosen    map[string]combat.Mode
	modes     map[string]combat.Mode // 目前生效的模式（戰鬥中可能被臨時改變）
	carry     map[string]combat.Vitals
	bag       map[string]map[string]int // 角色 ID → 道具 ID → 剩餘數量
	haul      map[string]*combat.Haul   // 角色 ID → 本趟尚未帶回的收穫
	found     map[string]*StageEvent    // 角色 ID → 進目前整備點前遇到的事件
	acts      map[string]Act            // 參戰者最近一次開始的攻擊
	strikes   strikes                   // 各參戰者最近一次攻擊的結果，換關時清空
	events    []combat.Event            // 整趟的事件（tick 已加上 offset），供重播戰報
	stageFrom int                       // 這一關的事件在 events 中的起點
	last      []Fighter                 // 上次廣播的參戰者狀態
	subs      map[*Subscriber]bool
	// away 是沒有訂閱者的角色剩餘的重連 tick 數，0 代表時限已過；尚未訂閱的角色也算。
	away map[string]int
	// limit 大於 0 時每一關開始時立即打完，最多推進這麼多 tick。
	limit combat.Tick
	// stages 依序記錄各關的戰報起點與參戰者名稱：敵人 ID 每關重複使用。
	stages  []stageLog
	push    *push                      // 進行中的連續推進，沒有時為 nil
	summary map[string]*AdvanceSummary // 角色 ID → 停在目前整備點的連續推進彙總
	layers  map[string]int             // 角色 ID → 已開放的層數
	opened  map[string]int             // 角色 ID → 這次開放的新層第 1 關（全塔序號）
	// observer 為 nil 時不回報指標；saving 是累計花在結算存檔的時間。
	observer Observer
	saving   time.Duration
	hits     map[string]int            // 這一關：角色 ID → 命中的段數
	hitAt    map[string]combat.Tick    // 角色 ID → 最近一次計入熟練度的 tick；範圍劍技同一段打中多人只算一次
	used     map[string]map[string]int // 這一關：角色 ID → 道具 ID → 消耗數量
	// drunk 是整備點喝掉、尚未在結算扣除的藥水：角色 ID → 道具 ID → 數量。
	drunk  map[string]map[string]int
	refill map[string]int // 角色 ID → 自動補給門檻（HP 百分比），0 是關閉
	// dropRate 是角色 ID → 掉落倍率。
	dropRate map[string]float64
	// gained 是這一關的結算，total 是整趟累計的結算，以角色 ID 索引。
	gained map[string]*Settlement
	total  map[string]*Settlement
}

// stageLog 是一關在整趟戰報中的範圍：從第 from 個事件起，名稱依 actors。
type stageLog struct {
	from   int
	actors map[string]narrate.Actor
}

// New 建立一趟 heroes 組隊的爬塔，敵人依人數縮放；第 i 位角色的 ID 是 PlayerID(i)。
// 至少一位角色需使用自動戰鬥模式。rng 只供這個房間使用。
func New(c *content.Content, heroes []Hero, rng *rand.Rand, opts ...Option) (*Room, error) {
	if len(heroes) == 0 {
		return nil, errors.New("建立戰鬥房間：沒有角色")
	}
	r := &Room{
		content:  c,
		actors:   map[string]narrate.Actor{},
		settles:  map[string]Settle{},
		abandons: map[string]func(){},
		dur:      map[string]int{},
		broke:    map[string]bool{},
		away:     map[string]int{},
		rng:      rng,
		commands: make(chan func()),
		over:     make(chan struct{}),
		done:     make(chan struct{}),
		phase:    PhaseFight,
		floor:    1,
		chosen:   map[string]combat.Mode{},
		modes:    map[string]combat.Mode{},
		carry:    map[string]combat.Vitals{},
		bag:      map[string]map[string]int{},
		haul:     map[string]*combat.Haul{},
		found:    map[string]*StageEvent{},
		acts:     map[string]Act{},
		subs:     map[*Subscriber]bool{},
		hits:     map[string]int{},
		hitAt:    map[string]combat.Tick{},
		used:     map[string]map[string]int{},
		drunk:    map[string]map[string]int{},
		refill:   map[string]int{},
		dropRate: map[string]float64{},
		gained:   map[string]*Settlement{},
		total:    map[string]*Settlement{},
		summary:  map[string]*AdvanceSummary{},
		layers:   map[string]int{},
		opened:   map[string]int{},
	}
	for _, opt := range opts {
		opt(r)
	}
	for i, hero := range heroes {
		id := PlayerID(i)
		if hero.Weapon != nil {
			w := *hero.Weapon // 不改呼叫端的資料
			hero.Weapon = &w
			r.dur[id] = w.Durability
		}
		player, weapon, err := r.build(hero, id)
		if err != nil {
			return nil, err
		}
		mode := hero.Mode
		if mode == "" {
			mode = combat.ModeAttack
		}
		r.dropRate[id] = combat.DropMultiplier(c.Rules.Attributes, hero.Luck)
		if !r.validRefill(hero.Refill) {
			return nil, fmt.Errorf("建立戰鬥房間：%w %d", ErrBadRefill, hero.Refill)
		}
		r.refill[id] = hero.Refill
		r.layers[id] = max(1, hero.Layers)
		r.base = append(r.base, player)
		r.players = append(r.players, id)
		r.chosen[id], r.modes[id] = mode, mode
		r.bag[id] = maps.Clone(hero.Items)
		r.haul[id] = &combat.Haul{Items: map[string]int{}}
		r.settles[id] = hero.Settle
		r.abandons[id] = hero.Abandon
		r.away[id] = c.Rules.ReconnectTicks
		r.heroes = append(r.heroes, hero)
		r.actors[id] = r.actor(hero, player, weapon)
	}
	if err := r.newStage(); err != nil {
		return nil, err
	}
	return r, nil
}

// actor 是角色在戰報中的資料。
func (r *Room) actor(h Hero, f combat.Fighter, weapon content.Weapon) narrate.Actor {
	return narrate.Actor{Name: h.Name, Team: playerTeam, MaxHP: f.MaxHP, BasicMotion: weapon.BasicAttack.Motion, BasicMove: narrate.BasicMoveID(weapon.ID)}
}

// applyEffects 把飾品特效套用到角色上。
func applyEffects(f *combat.Fighter, fx content.Effects) {
	f.SPRegenBonus = fx.SPRegen
	f.Auto.DodgeBonus = fx.DodgeChance
	if fx.ParryAttack > 0 {
		f.ParryBoost = &combat.ParryBoost{Ratio: fx.ParryAttack, Duration: combat.Tick(fx.ParryDuration)}
	}
}

// newStage 依目前的樓層、帶入的 HP / SP 與道具建立這一關的戰鬥。
func (r *Room) newStage() error {
	c := r.content
	r.fighters = r.fighters[:0]
	for _, id := range r.players {
		f := r.base[slices.Index(r.players, id)]
		auto := *f.Auto
		auto.Mode = r.chosen[id]
		f.Auto = &auto
		if v, ok := r.carry[id]; ok {
			v.HP, v.SP = min(v.HP, f.MaxHP), min(v.SP, f.MaxSP)
			f.Carry = &v
		}
		if f.Gear != nil { // 武器耐久沿用上一關結算後的值
			gear := *f.Gear
			gear.Durability = max(1, r.dur[id])
			f.Gear = &gear
		}
		for _, itemID := range slices.Sorted(maps.Keys(r.bag[id])) {
			if item, ok := combat.ItemFromContent(c.Items[itemID], r.bag[id][itemID]); ok && item.Quantity > 0 {
				f.Items = append(f.Items, item)
			}
		}
		r.fighters = append(r.fighters, f)
		r.modes[id] = r.chosen[id]
	}
	stage, ok := stageAt(c, r.floor)
	if !ok {
		return fmt.Errorf("建立戰鬥房間：第 %d 關%w", r.floor, ErrNoFloor)
	}
	r.opponents = r.opponents[:0]
	actors := map[string]narrate.Actor{}
	for _, id := range r.players {
		actors[id] = r.actors[id]
	}
	for i, id := range r.stageMonsters(stage) {
		statScale, rewardScale := stage.StatScale, stage.RewardScale
		if i >= len(stage.MonsterIDs) { // 稀有怪不隨層與關成長（MON-06）
			statScale, rewardScale = 1, 1
		}
		def, ok := c.Monsters[id]
		if !ok {
			return fmt.Errorf("建立戰鬥房間：找不到怪物 %q", id)
		}
		monster, err := combat.MonsterFromContent(def, c.Skills, monsterID(i), monsterTeam)
		if err != nil {
			return fmt.Errorf("建立戰鬥房間: %w", err)
		}
		if err := combat.SummonsFromContent(&monster, def, c); err != nil {
			return fmt.Errorf("建立戰鬥房間: %w", err)
		}
		soloHP, soloAttack := combat.SoloFactors(def.Solo, c.Rules.PartyScaling, len(r.players))
		monster = combat.ScaleStats(monster, statScale*soloHP, statScale*soloAttack)
		monster = combat.ScaleForParty(monster, c.Rules.PartyScaling, len(r.players))
		def.Rewards.Exp = int(math.Round(float64(def.Rewards.Exp) * rewardScale))
		def.Rewards.Coins = int(math.Round(float64(def.Rewards.Coins) * rewardScale))
		r.opponents = append(r.opponents, def)
		r.fighters = append(r.fighters, monster)
		actors[monsterID(i)] = narrate.Actor{Name: def.Name, Team: monsterTeam, MaxHP: monster.MaxHP}
	}
	var err error
	r.battle, err = combat.New(combat.RulesFromContent(c.Rules), slices.Clone(r.fighters), r.rng)
	if err != nil {
		return fmt.Errorf("建立戰鬥房間: %w", err)
	}
	r.actors = actors
	r.offset = r.clock
	r.stageFrom = len(r.events)
	r.stages = append(r.stages, stageLog{from: r.stageFrom, actors: actors})
	if len(r.stages) > 1 { // 戰報在關卡間分隔
		r.events = append(r.events, combat.Event{Kind: combat.EventStageStarted, Tick: r.clock, Floor: r.floor})
	}
	r.acts = map[string]Act{}
	r.strikes = newStrikes()
	r.last = nil
	return nil
}

// stageAt 回傳第 floor 關的內容：活動挑戰（content.EventFloor）是只有活動魔王的一關，不套用塔的倍率。
func stageAt(c *content.Content, floor int) (content.Stage, bool) {
	if floor != content.EventFloor {
		return c.Rules.Tower.Stage(floor)
	}
	event := c.Rules.EventBoss
	if event == nil {
		return content.Stage{}, false
	}
	return content.Stage{MonsterIDs: []string{event.MonsterID}, Boss: true, StatScale: 1, RewardScale: 1}, true
}

// stageMonsters 回傳這一關實際出場的敵人：非 BOSS 關依稀有怪的機率在最後多一隻（MON-06）。
func (r *Room) stageMonsters(stage content.Stage) []string {
	rare := r.content.Rules.Tower.Rare
	if stage.Boss || rare == nil || r.rng.Float64() >= rare.Chance {
		return stage.MonsterIDs
	}
	return append(slices.Clip(stage.MonsterIDs), rare.MonsterID)
}

// Run 推進爬塔：每收到一個 ticks 值推進一個 tick。關卡進行中推進戰鬥，整備點只計時，
// 這趟結束後只計算重連時限。沒有人觀看的戰鬥照常進行。
// ctx 取消，或這趟結束後沒有訂閱者、也沒有角色還能接回時返回。ctx 取消時進行中的爬塔
// 先中止並結算（見 abort）。Run 只能呼叫一次。
func (r *Room) Run(ctx context.Context, ticks <-chan time.Time) {
	defer func() {
		for s := range r.subs {
			r.drop(s)
		}
		close(r.done)
	}()
	if r.limit > 0 && ctx.Err() == nil {
		r.fastForward(ctx)
	}
	for r.phase != PhaseOver || len(r.subs) > 0 || r.awaiting() {
		select {
		case <-ctx.Done():
			r.abort(ctx)
			return
		case command := <-r.commands:
			command()
		case <-ticks:
			r.expire()
			switch r.phase {
			case PhaseFight:
				r.clock++
				r.step(ctx)
			case PhaseRest:
				r.clock++
				r.restFor++
				if r.deserted() {
					r.leave(ctx, true)
					r.publish(len(r.events), true)
				}
			}
		}
	}
}

// abort 在伺服器關閉時安全中止這趟爬塔（NFR-10）：先前各關尚未帶回的收穫全部入帳，
// 全隊視為回城；進行中的關卡作廢，沒有獎勵，也不扣道具與耐久。
func (r *Room) abort(ctx context.Context) {
	if r.phase == PhaseOver {
		return
	}
	slog.Info("中止爬塔", "floor", r.floor, "phase", r.phase)
	r.leave(ctx, true)
	r.publish(len(r.events), true)
}

// awaiting 回報是否還有角色在重連時限內。
func (r *Room) awaiting() bool {
	return slices.ContainsFunc(r.players, func(id string) bool { return r.away[id] > 0 })
}

// deserted 回報是否所有人都離線且超過了重連時限：沒有人在看，也沒有人能回來。
func (r *Room) deserted() bool { return len(r.subs) == 0 && !r.awaiting() }

// expire 讓斷線角色的重連時限經過一個 tick。
func (r *Room) expire() {
	for _, id := range r.players {
		if r.away[id] == 0 {
			continue
		}
		r.away[id]--
		if abandon := r.abandons[id]; r.away[id] == 0 && abandon != nil {
			abandon()
		}
	}
}

// Over 在這趟結束（回城或全滅）且結算完成時關閉。
func (r *Room) Over() <-chan struct{} { return r.over }

// Done 在 Run 返回時關閉。
func (r *Room) Done() <-chan struct{} { return r.done }

// Subscribe 在 Run 之前訂閱房間，讓所有成員從第一個 tick 起一起觀看。
// 只能在呼叫 Run 之前、由單一 goroutine 呼叫；參數同 Join。
func (r *Room) Subscribe(player, style string) *Subscriber {
	s := newSubscriber(player)
	r.add(s, style)
	return s
}

// Join 訂閱進行中的房間，也用於斷線的角色接回。player 是觀看者的角色 ID，決定快照中的自己
// 與附上的結算。第一則訊息是 battle.snapshot；style 不存在時使用混合風格。
//
// 角色超過重連時限，或這趟已結束而角色沒有在結束前斷線時回傳 ErrGone。
func (r *Room) Join(ctx context.Context, player, style string) (*Subscriber, error) {
	s := newSubscriber(player)
	var joined bool
	err := r.call(ctx, func() {
		remaining, away := r.away[player]
		if joined = remaining > 0 || (!away && r.phase != PhaseOver); joined {
			r.add(s, style)
		}
	})
	if err != nil {
		return nil, err
	}
	if !joined {
		return nil, ErrGone
	}
	return s, nil
}

func newSubscriber(player string) *Subscriber {
	return &Subscriber{ch: make(chan Message, subscriberBuffer), player: player}
}

func (r *Room) add(s *Subscriber, style string) {
	delete(r.away, s.player)
	r.subs[s] = true
	r.sendSnapshot(s, style)
}

// SetStyle 切換 s 的戰報風格，並送出換成新風格的 battle.snapshot。
func (r *Room) SetStyle(ctx context.Context, s *Subscriber, style string) error {
	return r.do(ctx, func() {
		if r.subs[s] {
			r.sendSnapshot(s, style)
		}
	})
}

// Leave 取消訂閱。held 回報角色是否因此 (或先前被移除時) 進入重連時限，之後可再 Join。
func (r *Room) Leave(ctx context.Context, s *Subscriber) (held bool, err error) {
	err = r.call(ctx, func() {
		if r.subs[s] {
			r.drop(s)
		}
		held = r.away[s.player] > 0
	})
	return held, err
}

// Continue 在整備點讓全隊進入下一關。呼叫端負責確認呼叫者是隊長。
// 停留未滿 rest_min_ticks 回傳 ErrTooSoon，不在整備點回傳 ErrNotResting。
func (r *Room) Continue(ctx context.Context) error { return r.proceed(ctx, false) }

// Advance 讓全隊連續推進（WLD-12）：逐關打到滿 advance_stages 關，或遇到提前停止的條件
// 才停在整備點。限制與 Continue 相同。
func (r *Room) Advance(ctx context.Context) error { return r.proceed(ctx, true) }

func (r *Room) proceed(ctx context.Context, advance bool) error {
	var err error
	if callErr := r.call(ctx, func() {
		switch {
		case r.phase != PhaseRest:
			err = ErrNotResting
		case r.restFor < r.content.Rules.RestMinTicks:
			err = ErrTooSoon
		default:
			next, ok := r.content.Rules.Tower.Next(r.floor)
			if !ok {
				err = ErrTopFloor
				return
			}
			previous, from := r.floor, len(r.events)
			r.floor = next
			if err = r.newStage(); err != nil {
				r.floor = previous
				return
			}
			if advance {
				r.push = r.newPush()
			}
			clear(r.summary)
			clear(r.opened)
			r.phase = PhaseFight
			r.publish(from, true)
			if r.limit > 0 {
				r.fastForward(ctx)
			}
		}
	}); callErr != nil {
		return callErr
	}
	return err
}

// Return 在整備點讓全隊回城，帶回本趟全部收穫，不受停留時間限制。
// 呼叫端負責確認呼叫者是隊長。
func (r *Room) Return(ctx context.Context) error {
	var err error
	if callErr := r.call(ctx, func() {
		if r.phase != PhaseRest {
			err = ErrNotResting
			return
		}
		r.leave(ctx, true)
		r.publish(len(r.events), true)
	}); callErr != nil {
		return callErr
	}
	return err
}

// SetMode 在整備點改變角色的戰鬥模式，下一關起生效。改完之後至少要有一人使用自動戰鬥。
func (r *Room) SetMode(ctx context.Context, player string, mode combat.Mode) error {
	var err error
	if callErr := r.call(ctx, func() {
		switch {
		case mode != combat.ModeAttack && mode != combat.ModeDefend:
			err = ErrBadMode
		case !slices.Contains(r.players, player):
			err = ErrNoPlayer
		case r.phase != PhaseRest:
			err = ErrNotResting
		default:
			previous := r.chosen[player]
			r.chosen[player] = mode
			if !slices.ContainsFunc(r.players, func(id string) bool { return r.chosen[id] == combat.ModeAttack }) {
				r.chosen[player] = previous
				err = ErrNoAttacker
				return
			}
			r.modes[player] = mode
			r.publish(len(r.events), false)
		}
	}); callErr != nil {
		return callErr
	}
	return err
}

// call 讓房間 goroutine 執行 command 並等它完成。
func (r *Room) call(ctx context.Context, command func()) error {
	finished := make(chan struct{})
	if err := r.do(ctx, func() {
		defer close(finished)
		command()
	}); err != nil {
		return err
	}
	<-finished
	return nil
}

// do 把 command 交給房間 goroutine 執行；回傳 nil 代表房間已收下。
func (r *Room) do(ctx context.Context, command func()) error {
	select {
	case r.commands <- command:
		return nil
	case <-r.done:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Room) step(ctx context.Context) {
	defer r.measure()()
	from := len(r.events)
	r.advance(ctx)
	r.publish(from, false)
}

// measure 開始計時一個 tick，回傳的函式回報扣掉結算存檔後的處理時間。
func (r *Room) measure() func() {
	if r.observer == nil {
		return func() {}
	}
	start, saving := time.Now(), r.saving
	return func() { r.observer.ObserveTick(time.Since(start) - (r.saving - saving)) }
}

// fastForward 不等 tick，把這一關一次打完（或打到上限為止），連續推進時接著打後面的關，
// 再一次送出全部戰報。超過上限的那一關之後依 tick 進行，打完即停止推進。
func (r *Room) fastForward(ctx context.Context) {
	from := len(r.events)
	for r.phase == PhaseFight {
		if r.clock-r.offset >= r.limit {
			if r.push != nil {
				r.push.overran = true
			}
			break
		}
		r.clock++
		done := r.measure()
		r.advance(ctx)
		done()
	}
	r.publish(from, true)
}

// advance 推進戰鬥一個 tick 並處理事件與勝負，事件記在 r.events；廣播由呼叫端負責。
func (r *Room) advance(ctx context.Context) {
	raw := r.battle.Step()
	events := make([]combat.Event, len(raw))
	for i, e := range raw {
		e.Tick += r.offset
		if e.ImpactTick > 0 {
			e.ImpactTick += r.offset
		}
		events[i] = e
	}
	r.events = append(r.events, events...)
	for _, e := range events {
		switch e.Kind {
		case combat.EventActionStarted:
			if e.ImpactTick == 0 { // 只有攻擊與道具帶生效時間；防禦的前搖不顯示招式
				delete(r.acts, e.ActorID)
				continue
			}
			r.strikes.started(e.ActorID)
			r.acts[e.ActorID] = Act{SkillID: e.SkillID, Name: r.actionName(e.SkillID, e.ItemID), Telegraph: e.Telegraph, TargetID: e.TargetID}
		case combat.EventHit:
			if r.hitAt[e.ActorID] != e.Tick {
				r.hits[e.ActorID]++
				r.hitAt[e.ActorID] = e.Tick
			}
			r.strikes.resolved(e, r.acts[e.ActorID].Name)
		case combat.EventParried, combat.EventDodged:
			r.strikes.resolved(e, r.acts[e.ActorID].Name)
		case combat.EventSummoned:
			// 小怪是戰鬥中途加入的：補上狀態列與戰報用的名稱。
			if f, ok := r.battle.Fighter(e.TargetID); ok {
				r.fighters = append(r.fighters, f)
				r.actors[f.ID] = narrate.Actor{Name: r.content.Monsters[e.MonsterID].Name, Team: monsterTeam, MaxHP: f.MaxHP}
			}
		case combat.EventFled:
			// 逃走的敵人移出狀態列；名稱仍留給戰報。
			r.fighters = slices.DeleteFunc(r.fighters, func(f combat.Fighter) bool { return f.ID == e.ActorID })
			delete(r.acts, e.ActorID)
		case combat.EventItemUsed:
			if r.used[e.ActorID] == nil {
				r.used[e.ActorID] = map[string]int{}
			}
			r.used[e.ActorID][e.ItemID]++
		case combat.EventModeChanged:
			r.modes[e.ActorID] = e.Mode
		}
	}
	if winner, ended := r.battle.Outcome(); ended {
		r.endStage(ctx, winner == playerTeam)
	}
}

// bossDrops 回傳過關時的額外掉落：被破壞部位的掉落（每位角色各自擲骰），
// 以及擊倒怪物的角色獨得的最後一擊掉落（角色 ID → 掉落）。全滅時沒有。
func (r *Room) bossDrops(victory bool) (parts []content.Drop, lastHits map[string][]content.Drop) {
	if !victory {
		return nil, nil
	}
	lastHits = map[string][]content.Drop{}
	for i, def := range r.opponents {
		id := monsterID(i)
		for _, state := range r.battle.Parts(id) {
			if !state.Broken {
				continue
			}
			for _, p := range def.Parts {
				if p.ID == state.ID {
					parts = append(parts, p.Drops...)
				}
			}
		}
		if killer := r.battle.Killer(id); def.LastHitDrop != nil && killer != "" && r.actors[killer].Team == playerTeam {
			lastHits[killer] = append(lastHits[killer], *def.LastHitDrop)
		}
	}
	return parts, lastHits
}

// endStage 在一關分出勝負時結算。過關：經驗、熟練度與消耗的道具立即入帳，晶幣與掉落
// 進入本趟收穫，進入整備點（全員離線時直接回城）。全滅：失去全部素材與一半晶幣，這趟結束。
// 活動挑戰只有一關：勝利時獎勵全部立即入帳，這趟結束。
// 進入整備點時可能遇到關卡間事件；連續推進中沒有停下的理由時直接開打下一關。
func (r *Room) endStage(ctx context.Context, victory bool) {
	results := make([]Result, len(r.players))
	defeated := r.defeated()
	partDrops, lastHits := r.bossDrops(victory)
	event := r.floor == content.EventFloor
	tallies := combat.Tallies(r.events[r.stageFrom:])
	for i, id := range r.players {
		results[i] = Result{Victory: victory, Wiped: !victory, Hits: r.hits[id], Used: r.spent(id), Tally: tallies[id]}
		r.noteWear(id, &results[i])
		if victory {
			results[i].Kills = map[string]int{}
			for _, def := range defeated {
				results[i].Kills[def.ID]++
			}
		}
		if victory && !event {
			results[i].Cleared = r.floor
			results[i].Unlocks = r.content.Rules.Tower.Unlocks(r.floor) // 所有參戰者都解鎖，倒地的也算
			r.noteOpened(id, results[i].Unlocks)
		}
		for item, n := range r.used[id] {
			r.bag[id][item] -= n
		}
		if !victory {
			continue
		}
		// 擲骰留在房間 goroutine 依角色順序進行，結果可由種子重現。
		reward := combat.RollReward(defeated, r.dropRate[id], r.rng)
		reward.AddItems(combat.RollDrops(partDrops, r.dropRate[id], r.rng))
		for _, d := range lastHits[id] {
			if p := d.Chance * r.dropRate[id]; p >= 1 || r.rng.Float64() < p {
				reward.Items[d.ItemID]++
			}
		}
		if event {
			results[i].Reward, results[i].EventKill = reward, true
			continue
		}
		results[i].Reward.Exp = reward.Exp
		r.haul[id].Add(reward)
		state, _ := r.battle.State(id)
		r.carry[id] = combat.Vitals{HP: max(1, state.HP), SP: state.SP}
	}
	if !victory {
		for i, id := range r.players {
			kept := r.haul[id].AfterWipe()
			results[i].Reward.Coins, results[i].Reward.Items = kept.Coins, kept.Items
		}
	}
	clear(r.broke)
	saved := r.save(ctx, results, !victory || event)
	for i, id := range r.players {
		r.applyWear(id, results[i])
	}
	for i, id := range r.players {
		r.gained[id] = saved[i]
	}
	r.hits = map[string]int{}
	r.hitAt = map[string]combat.Tick{}
	r.used = map[string]map[string]int{}
	clear(r.drunk)

	switch {
	case !victory:
		for _, id := range r.players {
			r.noteLoss(id)
		}
		r.push = nil
		r.finishRun(false)
	case event:
		r.finishRun(true)
	case r.deserted():
		r.leave(ctx, true)
	default:
		// 戰鬥中臨時改變的模式在整備點恢復成原本的選擇。
		for _, id := range r.players {
			r.modes[id] = r.chosen[id]
		}
		r.phase, r.restFor = PhaseRest, 0
		// 自動補給在關卡間事件之後：陷阱扣掉的 HP 也補得回來。
		r.stageEvent()
		r.resupply()
		r.afterStage(saved)
	}
}

// defeated 回傳過關時算作擊倒的敵人：逃走的沒有獎勵，也不計入擊倒數。
func (r *Room) defeated() []content.Monster {
	var out []content.Monster
	for i, def := range r.opponents {
		if !r.battle.Fled(monsterID(i)) {
			out = append(out, def)
		}
	}
	return out
}

// noteOpened 記下這次解鎖中第一次開放的新層。
func (r *Room) noteOpened(id string, unlocks []int) {
	for _, floor := range unlocks {
		if layer, _ := r.content.Rules.Tower.Split(floor); layer > r.layers[id] {
			r.layers[id], r.opened[id] = layer, floor
		}
	}
}

// leave 讓全隊回城：本趟收穫全部入帳，這趟結束。
func (r *Room) leave(ctx context.Context, returned bool) {
	results := make([]Result, len(r.players))
	for i, id := range r.players {
		// 進行中的關卡作廢時（中止爬塔），只扣先前在整備點喝掉的藥水。
		results[i] = Result{Victory: true, Reward: combat.Reward{Coins: r.haul[id].Coins, Items: r.haul[id].Items}, Used: r.drunk[id]}
	}
	r.save(ctx, results, true)
	clear(r.drunk)
	r.finishRun(returned)
}

// finishRun 結束這趟。先關閉再廣播：收到結束訊息的訂閱者一定看得到 Over 已關閉，
// 結算在這之前完成，下一趟讀到的是更新後的角色。
func (r *Room) finishRun(returned bool) {
	r.phase, r.returned = PhaseOver, returned
	close(r.over)
}

// noteLoss 在全滅時把失去的晶幣與素材記在這趟的結算上。
func (r *Room) noteLoss(id string) {
	total := r.total[id]
	if total == nil {
		return
	}
	kept := r.haul[id].AfterWipe()
	total.LostCoins = r.haul[id].Coins - kept.Coins
	total.LostItems = r.itemList(r.haul[id].Items)
}

// save 保存各角色的結果，回傳這次保存的結算（沒有保存函式，或沒有內容且 force 為 false 時為 nil），並累計到整趟的結算。
// 連線中斷不取消保存。
func (r *Room) save(ctx context.Context, results []Result, force bool) []*Settlement {
	defer func(start time.Time) { r.saving += time.Since(start) }(time.Now())
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	saved := make([]*Settlement, len(r.players))
	var wg sync.WaitGroup
	for i, id := range r.players {
		settle, result := r.settles[id], results[i]
		if settle == nil || (!force && result.empty()) {
			continue
		}
		wg.Go(func() {
			s, err := settle(ctx, result)
			if err != nil {
				slog.Error("戰鬥結算失敗", "player", id, "result", result, "error", err)
				s = Settlement{}
			}
			s.Saved = err == nil
			saved[i] = &s
		})
	}
	wg.Wait()
	for i, id := range r.players {
		if saved[i] == nil {
			continue
		}
		if r.total[id] == nil {
			r.total[id] = &Settlement{Saved: true, Items: []ItemGain{}, Used: []ItemGain{}, Unlocked: []string{}}
		}
		r.total[id].merge(*saved[i])
	}
	return saved
}

func (r *Room) sendSnapshot(s *Subscriber, style string) {
	if _, ok := r.content.Styles[style]; !ok {
		style = content.StyleMixed
	}
	// 換風格時從第一個事件重播，已顯示的戰報一併換成新風格。
	s.narrator = narrate.New(r.content, style, playerTeam, r.actors)
	var styles []StyleOption
	for _, id := range r.content.StyleIDs() {
		styles = append(styles, StyleOption{ID: id, Name: r.content.Styles[id].Name})
	}
	r.send(s, Message{Type: TypeSnapshot, Data: Snapshot{
		Style:  style,
		Styles: styles,
		You:    s.player,
		Update: r.update(s.player, r.states(), r.narrate(s.narrator, 0)),
	}})
	if r.phase == PhaseRest {
		r.sendRest(s)
	}
}

// sendRest 送出整備點的收穫與可繼續的時間。
func (r *Room) sendRest(s *Subscriber) {
	haul := r.haul[s.player]
	r.send(s, Message{Type: TypeIntermission, Data: Intermission{
		Cleared:    r.floor,
		Next:       r.nextFloor(),
		ContinueAt: int(r.clock) + max(0, r.content.Rules.RestMinTicks-r.restFor),
		Gained:     r.gained[s.player],
		Haul:       Haul{Coins: haul.Coins, Items: r.itemList(haul.Items)},
		Event:      r.found[s.player],
		Potions:    r.potions(s.player),
		Upcoming:   r.preview(r.nextFloor()),
		Opened:     r.preview(r.opened[s.player]),
		Advance:    r.summary[s.player],
		Gear:       r.gearView(s.player),
	}})
}

// preview 回傳第 floor 關的資訊；沒有這一關時是 nil。
func (r *Room) preview(floor int) *StagePreview {
	p, ok := PreviewStage(r.content, floor)
	if !ok {
		return nil
	}
	return &p
}

// narrate 把第 from 個事件起的戰報依各關的參戰者名稱轉成文字。
func (r *Room) narrate(n *narrate.Narrator, from int) []narrate.Line {
	var lines []narrate.Line
	for i, stage := range r.stages {
		end := len(r.events)
		if i+1 < len(r.stages) {
			end = r.stages[i+1].from
		}
		if start := max(from, stage.from); start < end {
			n.SetActors(stage.actors)
			lines = append(lines, n.Narrate(r.events[start:end])...)
		}
	}
	return lines
}

// publish 把目前狀態與第 from 個事件起的戰報送給所有訂閱者。force 為 false 且狀態與戰報都沒變時不送。
func (r *Room) publish(from int, force bool) {
	fighters := r.states()
	if !force && from == len(r.events) && slices.EqualFunc(fighters, r.last, sameFighter) {
		return
	}
	r.last = fighters
	for s := range r.subs {
		r.send(s, Message{Type: TypeEvents, Data: r.update(s.player, fighters, r.narrate(s.narrator, from))})
		if r.phase == PhaseRest && r.restFor == 0 {
			r.sendRest(s)
		}
	}
}

// send 不阻塞房間：跟不上的訂閱者直接移除。
func (r *Room) send(s *Subscriber, m Message) {
	select {
	case s.ch <- m:
	default:
		r.drop(s)
	}
}

// drop 移除訂閱者。這趟進行中角色失去最後一個訂閱者時開始計算重連時限。
func (r *Room) drop(s *Subscriber) {
	delete(r.subs, s)
	close(s.ch)
	if r.phase == PhaseOver {
		return
	}
	for other := range r.subs {
		if other.player == s.player {
			return
		}
	}
	r.away[s.player] = r.content.Rules.ReconnectTicks
}

// update 組出給角色 player 的觀看者的更新。
func (r *Room) update(player string, fighters []Fighter, lines []narrate.Line) Update {
	over := r.phase == PhaseOver
	u := Update{
		Phase:     string(r.phase),
		Floor:     r.floor,
		Tick:      int(r.clock),
		Ended:     over,
		Victory:   over && r.returned,
		Advancing: r.phase == PhaseFight && r.push != nil,
		Fighters:  fighters,
		Lines:     make([]Line, len(lines)),
	}
	if over {
		u.Settlement = r.total[player]
		u.Stats = r.runStats()
	}
	for i, l := range lines {
		u.Lines[i] = Line{Seq: l.Seq, Tick: int(l.Tick), Category: l.Category, Text: l.Text,
			Tags: l.Tags, DamageAt: l.DamageAt, DamageLen: l.DamageLen,
			MoveID: l.MoveID, MoveAt: l.MoveAt, MoveLen: l.MoveLen}
	}
	return u
}

// runStats 依進場順序回傳全隊整趟的戰鬥統計，所有觀看者看到的相同。
func (r *Room) runStats() []Stat {
	tallies := combat.Tallies(r.events)
	out := make([]Stat, len(r.players))
	for i, id := range r.players {
		t := tallies[id]
		out[i] = Stat{ID: id, Name: r.actors[id].Name, Damage: t.Damage, Parries: t.Parries, Taken: t.Taken, Switches: t.Switches}
	}
	return out
}

// states 回傳所有參戰者狀態的副本。
func (r *Room) states() []Fighter {
	out := make([]Fighter, len(r.fighters))
	for i, f := range r.fighters {
		state, _ := r.battle.State(f.ID)
		out[i] = Fighter{
			ID: f.ID, Name: r.actors[f.ID].Name, Team: f.Team,
			HP: state.HP, MaxHP: f.MaxHP, SP: state.SP, MaxSP: f.MaxSP,
			Phase: string(state.Phase), Mode: string(r.modes[f.ID]),
		}
		// 整備點顯示帶到下一關的 HP / SP，包含關卡間事件的影響。
		if v, ok := r.carry[f.ID]; ok && r.phase == PhaseRest {
			out[i].HP, out[i].SP = v.HP, v.SP
			if state.Phase == combat.PhaseDefeated { // 過關後倒地的角色已起身
				out[i].Phase = string(combat.PhaseReady)
			}
		}
		if f.Team != playerTeam {
			out[i].Strike = r.strikes.of(f.ID)
		} else {
			out[i].Weapon = r.weaponView(f.ID)
		}
		for _, s := range r.battle.Statuses(f.ID) {
			out[i].Statuses = append(out[i].Statuses, r.content.Template(content.StyleMixed, "label_status_"+string(s), 0))
		}
		for _, p := range r.battle.Parts(f.ID) {
			out[i].Parts = append(out[i].Parts, Part{ID: p.ID, Name: p.Name, HP: p.HP, MaxHP: p.MaxHP, Broken: p.Broken})
		}
		if state.Phase == combat.PhaseWindup || state.Phase == combat.PhaseActive {
			if act, ok := r.acts[f.ID]; ok {
				act.ImpactTick = int(state.PhaseEnd + r.offset)
				out[i].Act = &act
			}
		}
	}
	return out
}

// itemList 依道具 ID 順序列出道具名稱與數量。
func (r *Room) itemList(items map[string]int) []ItemGain {
	out := []ItemGain{}
	for _, id := range slices.Sorted(maps.Keys(items)) {
		if items[id] > 0 {
			out = append(out, ItemGain{Name: r.content.Items[id].Name, Quantity: items[id]})
		}
	}
	return out
}

func (r *Room) actionName(skillID, itemID string) string {
	if item, ok := r.content.Items[itemID]; ok {
		return item.Name
	}
	if s, ok := r.content.Skills[skillID]; ok {
		return s.Name
	}
	return r.content.Template(content.StyleMixed, "label_basic_attack", 0)
}

func sameFighter(a, b Fighter) bool { return reflect.DeepEqual(a, b) }

// Player 回傳觀看者的角色 ID。
func (s *Subscriber) Player() string { return s.player }

// nextFloor 回傳繼續時的關；已是本層最後一關時是 0。
func (r *Room) nextFloor() int {
	next, _ := r.content.Rules.Tower.Next(r.floor)
	return next
}
