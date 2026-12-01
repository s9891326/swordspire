// Package battle 是戰鬥房間：一個房間一場戰鬥，由房間 goroutine 推進與廣播。
// 所有訂閱者依相同順序收到相同的事件。
package battle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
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
	monsterID   = "m1"
	playerTeam  = "players"
	monsterTeam = "monsters"
	// firstFloor 是爬塔循環實作前固定顯示的樓層。
	firstFloor = 1
	// subscriberBuffer 是訂閱者可累積未讀的訊息數，超過即視為過慢。
	subscriberBuffer = 64
)

var (
	// ErrClosed 表示房間已關閉。
	ErrClosed = errors.New("戰鬥房間已關閉")
	// ErrGone 表示角色無法接回這場戰鬥。
	ErrGone = errors.New("無法接回這場戰鬥")
	// ErrUnknownWeapon 表示沒有這種武器。
	ErrUnknownWeapon = errors.New("未知的武器")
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
	Defense  int
	SkillIDs []string       // 可使用的劍技，需屬於這把武器
	Mode     combat.Mode    // 出發時選擇的戰鬥模式，空值是自動戰鬥
	Items    map[string]int // 帶進戰鬥的道具 ID → 數量；戰鬥中用不到的道具忽略
	Settle   Settle         // nil 時不保存這位角色的結果
	// Abandon 在角色超過重連時限時由房間 goroutine 呼叫，不可呼叫這個房間的方法；可為 nil。
	Abandon func()
}

// Result 是一場戰鬥結束時玩家角色的結果。
type Result struct {
	Victory bool
	Reward  combat.Reward  // 全滅時是零值
	Hits    int            // 角色命中的段數，用於武器熟練度
	Used    map[string]int // 消耗掉的道具 ID → 數量，勝敗都要扣除
}

// Settle 保存一位角色的戰鬥結果並回報變化。每場每位角色最多呼叫一次；
// 不同角色的呼叫會同時進行。
type Settle func(ctx context.Context, r Result) (Settlement, error)

// Subscriber 接收房間的訊息。
type Subscriber struct {
	ch     chan Message
	player string // 觀看者的角色 ID
	// 以下只由房間 goroutine 使用（Run 之前由 Subscribe 設定）。
	narrator *narrate.Narrator
}

// Messages 依序回傳房間的訊息。取消訂閱、跟不上進度或房間關閉時 channel 會關閉。
func (s *Subscriber) Messages() <-chan Message { return s.ch }

// Room 是一場戰鬥的房間。戰鬥狀態只由 Run 的 goroutine 讀寫，
// 其他方法透過 channel 把指令傳給它。
type Room struct {
	content  *content.Content
	actors   map[string]narrate.Actor
	players  []string          // 角色 ID，依進場順序
	settles  map[string]Settle // 角色 ID → 結算函式
	abandons map[string]func() // 角色 ID → 超過重連時限時的通知
	opponent content.Monster
	rng      *rand.Rand // 只由 Run 的 goroutine 使用

	commands chan func()
	over     chan struct{} // 分出勝負時關閉
	done     chan struct{} // Run 結束時關閉

	// 以下只由 Run 的 goroutine 使用。
	battle   *combat.Battle
	fighters []combat.Fighter // 進場順序
	modes    map[string]combat.Mode
	acts     map[string]Act // 參戰者最近一次開始的攻擊
	events   []combat.Event // 整場戰鬥的事件，供重播戰報
	last     []Fighter      // 上次廣播的參戰者狀態
	subs     map[*Subscriber]bool
	// away 是沒有訂閱者的角色剩餘的重連 tick 數，0 代表時限已過；尚未訂閱的角色也算。
	away map[string]int
	hits map[string]int            // 角色 ID → 命中的段數
	used map[string]map[string]int // 角色 ID → 道具 ID → 消耗數量
	// settlements 在分出勝負並結算後設定，以角色 ID 索引。
	settlements map[string]*Settlement
}

// New 建立一場 heroes 組隊對戰的戰鬥，敵人依人數縮放；第 i 位角色的 ID 是 PlayerID(i)。
// 至少一位角色需使用自動戰鬥模式。rng 只供這個房間使用。
func New(c *content.Content, heroes []Hero, rng *rand.Rand) (*Room, error) {
	if len(heroes) == 0 {
		return nil, errors.New("建立戰鬥房間：沒有角色")
	}
	r := &Room{
		content:     c,
		actors:      map[string]narrate.Actor{},
		settles:     map[string]Settle{},
		abandons:    map[string]func(){},
		away:        map[string]int{},
		rng:         rng,
		commands:    make(chan func()),
		over:        make(chan struct{}),
		done:        make(chan struct{}),
		modes:       map[string]combat.Mode{},
		acts:        map[string]Act{},
		subs:        map[*Subscriber]bool{},
		hits:        map[string]int{},
		used:        map[string]map[string]int{},
		settlements: map[string]*Settlement{},
	}
	for i, hero := range heroes {
		id := PlayerID(i)
		weapon, ok := c.Weapons[hero.WeaponID]
		if !ok {
			return nil, fmt.Errorf("%w：%q", ErrUnknownWeapon, hero.WeaponID)
		}
		weapon.SkillIDs = hero.SkillIDs
		base := combat.Fighter{
			ID: id, Team: playerTeam,
			MaxHP: hero.HP, MaxSP: hero.SP,
			Attack: hero.Attack, Strength: hero.Strength, Defense: hero.Defense,
		}
		mode := hero.Mode
		if mode == "" {
			mode = combat.ModeAttack
		}
		player, err := combat.CharacterFromContent(base, weapon, c.Skills, c.Rules, mode, hero.Agility)
		if err != nil {
			return nil, fmt.Errorf("建立戰鬥房間: %w", err)
		}
		for _, itemID := range slices.Sorted(maps.Keys(hero.Items)) {
			if item, ok := combat.ItemFromContent(c.Items[itemID], hero.Items[itemID]); ok {
				player.Items = append(player.Items, item)
			}
		}
		r.fighters = append(r.fighters, player)
		r.players = append(r.players, id)
		r.modes[id] = mode
		r.settles[id] = hero.Settle
		r.abandons[id] = hero.Abandon
		r.away[id] = c.Rules.ReconnectTicks
		r.actors[id] = narrate.Actor{Name: hero.Name, Team: playerTeam, MaxHP: player.MaxHP, BasicMotion: weapon.BasicAttack.Motion}
	}
	def, ok := c.Monsters[c.Rules.OpponentID]
	if !ok {
		return nil, fmt.Errorf("建立戰鬥房間：找不到怪物 %q", c.Rules.OpponentID)
	}
	monster, err := combat.MonsterFromContent(def, c.Skills, monsterID, monsterTeam)
	if err != nil {
		return nil, fmt.Errorf("建立戰鬥房間: %w", err)
	}
	monster = combat.ScaleForParty(monster, c.Rules.PartyScaling, len(heroes))
	r.opponent = def
	r.fighters = append(r.fighters, monster)
	r.actors[monsterID] = narrate.Actor{Name: def.Name, Team: monsterTeam, MaxHP: monster.MaxHP}
	r.battle, err = combat.New(combat.RulesFromContent(c.Rules), r.fighters, rng)
	if err != nil {
		return nil, fmt.Errorf("建立戰鬥房間: %w", err)
	}
	return r, nil
}

// Run 推進戰鬥：每收到一個 ticks 值推進一個 tick，分出勝負後戰鬥不再推進，只計算重連時限。
// 沒有人觀看的戰鬥照常進行。ctx 取消，或分出勝負後沒有訂閱者、也沒有角色還能接回時返回。
// Run 只能呼叫一次。
func (r *Room) Run(ctx context.Context, ticks <-chan time.Time) {
	defer func() {
		for s := range r.subs {
			r.drop(s)
		}
		close(r.done)
	}()
	for !r.ended() || len(r.subs) > 0 || r.awaiting() {
		select {
		case <-ctx.Done():
			return
		case command := <-r.commands:
			command()
		case <-ticks:
			r.expire()
			if !r.ended() {
				r.step(ctx)
			}
		}
	}
}

func (r *Room) ended() bool {
	_, ended := r.battle.Outcome()
	return ended
}

// awaiting 回報是否還有角色在重連時限內。
func (r *Room) awaiting() bool {
	return slices.ContainsFunc(r.players, func(id string) bool { return r.away[id] > 0 })
}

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

// Over 在分出勝負且結算完成時關閉。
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
// 角色超過重連時限，或戰鬥已分出勝負而角色沒有在分出勝負前斷線時回傳 ErrGone。
func (r *Room) Join(ctx context.Context, player, style string) (*Subscriber, error) {
	s := newSubscriber(player)
	var joined bool
	err := r.call(ctx, func() {
		remaining, away := r.away[player]
		if joined = remaining > 0 || (!away && !r.ended()); joined {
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
	events := r.battle.Step()
	r.events = append(r.events, events...)
	for _, e := range events {
		switch e.Kind {
		case combat.EventActionStarted:
			if e.ImpactTick == 0 { // 只有攻擊與道具帶生效時間；防禦的前搖不顯示招式
				delete(r.acts, e.ActorID)
				continue
			}
			r.acts[e.ActorID] = Act{SkillID: e.SkillID, Name: r.actionName(e.SkillID, e.ItemID), Telegraph: e.Telegraph, TargetID: e.TargetID}
		case combat.EventHit:
			r.hits[e.ActorID]++
		case combat.EventItemUsed:
			if r.used[e.ActorID] == nil {
				r.used[e.ActorID] = map[string]int{}
			}
			r.used[e.ActorID][e.ItemID]++
		case combat.EventModeChanged:
			r.modes[e.ActorID] = e.Mode
		}
	}
	winner, ended := r.battle.Outcome()
	if ended {
		r.finish(ctx, winner == playerTeam)
		// 先關閉再廣播：收到結束訊息的訂閱者一定看得到 Over 已關閉。
		// 結算在這之前完成，下一場戰鬥讀到的是更新後的角色。
		close(r.over)
	}

	fighters := r.states()
	if len(events) == 0 && slices.EqualFunc(fighters, r.last, sameFighter) {
		return
	}
	r.last = fighters
	for s := range r.subs {
		r.send(s, Message{Type: TypeEvents, Data: r.update(s.player, fighters, s.narrator.Narrate(events))})
	}
}

// finish 結算分出勝負的戰鬥，每位角色各自擲掉落並保存。連線中斷不取消保存。
func (r *Room) finish(ctx context.Context, victory bool) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	saved := make([]*Settlement, len(r.players))
	var wg sync.WaitGroup
	for i, id := range r.players {
		settle := r.settles[id]
		if settle == nil {
			continue
		}
		result := Result{Victory: victory, Hits: r.hits[id], Used: r.used[id]}
		if victory {
			// 擲骰留在房間 goroutine 依角色順序進行，結果可由種子重現。
			result.Reward = combat.RollReward([]content.Monster{r.opponent}, r.rng)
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
		r.settlements[id] = saved[i]
	}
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
		Floor:  firstFloor,
		You:    s.player,
		Update: r.update(s.player, r.states(), s.narrator.Narrate(r.events)),
	}})
}

// send 不阻塞房間：跟不上的訂閱者直接移除。
func (r *Room) send(s *Subscriber, m Message) {
	select {
	case s.ch <- m:
	default:
		r.drop(s)
	}
}

// drop 移除訂閱者。戰鬥中角色失去最後一個訂閱者時開始計算重連時限。
func (r *Room) drop(s *Subscriber) {
	delete(r.subs, s)
	close(s.ch)
	if r.ended() {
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
	winner, ended := r.battle.Outcome()
	u := Update{
		Settlement: r.settlements[player],
		Tick:       int(r.battle.Tick()),
		Ended:      ended,
		Victory:    ended && winner == playerTeam,
		Fighters:   fighters,
		Lines:      make([]Line, len(lines)),
	}
	for i, l := range lines {
		u.Lines[i] = Line{Seq: l.Seq, Tick: int(l.Tick), Category: l.Category, Text: l.Text}
	}
	return u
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
		if state.Phase == combat.PhaseWindup || state.Phase == combat.PhaseActive {
			if act, ok := r.acts[f.ID]; ok {
				act.ImpactTick = int(state.PhaseEnd)
				out[i].Act = &act
			}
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

func sameFighter(a, b Fighter) bool {
	actA, actB := a.Act, b.Act
	a.Act, b.Act = nil, nil
	if a != b || (actA == nil) != (actB == nil) {
		return false
	}
	return actA == nil || *actA == *actB
}
