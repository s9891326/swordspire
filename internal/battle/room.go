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

	"math/rand/v2"
	"slices"
	"strconv"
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
	// ErrNotFighting 表示房間不在關卡進行中，不能撤退。
	ErrNotFighting = errors.New("目前不在戰鬥中")
)

// PlayerID 是第 i 位角色（從 0 起算）在戰鬥中的 ID。
func PlayerID(i int) string { return "p" + strconv.Itoa(i+1) }

// instantTicks 是瞬間結算一關最多推進的 tick 數（約 20 分鐘的戰鬥）。
// 超過仍未分出勝負時，剩下的部分照一般節奏進行。
const instantTicks = 12000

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
	returned  bool             // 這趟是回城（含撤退）而不是全滅
	retreated string           // 這趟以撤退結束的原因，其他結束方式為空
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
	// start 是起始關，best 是這一趟通過的最高關；runLog 為 nil 時不回報這一趟。
	start  int
	best   int
	runLog func(ctx context.Context, run RunLog)
	// bossClear 為 nil 時不回報 BOSS 過關。
	bossClear func(ctx context.Context, floor int, members []RunMember)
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
	r.start = r.floor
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
// 這趟結束後只計算重連時限。沒有人觀看的戰鬥照常進行，但所有人離線且超過重連時限時撤退。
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
				if r.deserted() {
					r.retreat(ctx, RetreatDeserted)
					r.publish(len(r.events), true)
					break
				}
				r.clock++
				r.step(ctx)
			case PhaseRest:
				r.clock++
				r.restFor++
				if r.deserted() {
					r.leave(ctx, false)
					r.publish(len(r.events), true)
				}
			}
		}
	}
}

// abort 在伺服器關閉時安全中止這趟爬塔（NFR-10）：先前各關尚未帶回的收穫全部入帳，
// 全隊視為回城；進行中的關卡作廢，沒有獎勵，也不扣道具，但武器的磨損與碎裂照常保存。
func (r *Room) abort(ctx context.Context) {
	if r.phase == PhaseOver {
		return
	}
	slog.Info("中止爬塔", "floor", r.floor, "phase", r.phase)
	r.leave(ctx, r.phase == PhaseFight)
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

// nextFloor 回傳繼續時的關；已是本層最後一關時是 0。
func (r *Room) nextFloor() int {
	next, _ := r.content.Rules.Tower.Next(r.floor)
	return next
}
