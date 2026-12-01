// Package battle 是戰鬥房間：一個房間一場戰鬥，由房間 goroutine 推進與廣播。
package battle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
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
	playerID    = "p1"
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
	// ErrUnknownWeapon 表示沒有這種武器。
	ErrUnknownWeapon = errors.New("未知的武器")
)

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
	SkillIDs []string // 可使用的劍技，需屬於這把武器
}

// Result 是一場戰鬥結束時玩家角色的結果。
type Result struct {
	Victory bool
	Reward  combat.Reward // 全滅時是零值
	Hits    int           // 角色命中的段數，用於武器熟練度
}

// Settle 保存戰鬥結果並回報角色的變化。由房間 goroutine 呼叫，每場最多一次。
type Settle func(ctx context.Context, r Result) (Settlement, error)

// Subscriber 接收房間的訊息。
type Subscriber struct {
	ch chan Message
	// 以下只由房間 goroutine 使用。
	narrator *narrate.Narrator
}

// Messages 依序回傳房間的訊息。取消訂閱、跟不上進度或房間關閉時 channel 會關閉。
func (s *Subscriber) Messages() <-chan Message { return s.ch }

// Room 是一場戰鬥的房間。戰鬥狀態只由 Run 的 goroutine 讀寫，
// 其他方法透過 channel 把指令傳給它。
type Room struct {
	content  *content.Content
	actors   map[string]narrate.Actor
	settle   Settle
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
	joined   bool // 曾有人訂閱
	hits     int  // 玩家角色命中的段數
	// settlement 在分出勝負並結算後設定。
	settlement *Settlement
}

// New 建立一場 hero 的單人戰鬥。rng 只供這個房間使用；settle 為 nil 時不保存結果。
func New(c *content.Content, hero Hero, rng *rand.Rand, settle Settle) (*Room, error) {
	weapon, ok := c.Weapons[hero.WeaponID]
	if !ok {
		return nil, fmt.Errorf("%w：%q", ErrUnknownWeapon, hero.WeaponID)
	}
	weapon.SkillIDs = hero.SkillIDs
	base := combat.Fighter{
		ID: playerID, Team: playerTeam,
		MaxHP: hero.HP, MaxSP: hero.SP,
		Attack: hero.Attack, Strength: hero.Strength, Defense: hero.Defense,
	}
	player, err := combat.CharacterFromContent(base, weapon, c.Skills, c.Rules, combat.ModeAttack, hero.Agility)
	if err != nil {
		return nil, fmt.Errorf("建立戰鬥房間: %w", err)
	}
	def, ok := c.Monsters[c.Rules.OpponentID]
	if !ok {
		return nil, fmt.Errorf("建立戰鬥房間：找不到怪物 %q", c.Rules.OpponentID)
	}
	monster, err := combat.MonsterFromContent(def, c.Skills, monsterID, monsterTeam)
	if err != nil {
		return nil, fmt.Errorf("建立戰鬥房間: %w", err)
	}
	fighters := []combat.Fighter{player, monster}
	b, err := combat.New(combat.RulesFromContent(c.Rules), fighters, rng)
	if err != nil {
		return nil, fmt.Errorf("建立戰鬥房間: %w", err)
	}
	return &Room{
		content: c,
		actors: map[string]narrate.Actor{
			playerID:  {Name: hero.Name, Team: playerTeam, MaxHP: player.MaxHP, BasicMotion: weapon.BasicAttack.Motion},
			monsterID: {Name: def.Name, Team: monsterTeam, MaxHP: monster.MaxHP},
		},
		settle:   settle,
		opponent: def,
		rng:      rng,
		commands: make(chan func()),
		over:     make(chan struct{}),
		done:     make(chan struct{}),
		battle:   b,
		fighters: fighters,
		modes:    map[string]combat.Mode{playerID: combat.ModeAttack},
		acts:     map[string]Act{},
		subs:     map[*Subscriber]bool{},
	}, nil
}

// Run 推進戰鬥：每收到一個 ticks 值推進一個 tick，分出勝負後不再推進。
// ctx 取消，或曾有人訂閱而現在沒有訂閱者時返回。Run 只能呼叫一次。
func (r *Room) Run(ctx context.Context, ticks <-chan time.Time) {
	defer func() {
		for s := range r.subs {
			r.drop(s)
		}
		close(r.done)
	}()
	for !r.joined || len(r.subs) > 0 {
		select {
		case <-ctx.Done():
			return
		case command := <-r.commands:
			command()
		case <-ticks:
			if _, ended := r.battle.Outcome(); ended {
				ticks = nil
				continue
			}
			r.step(ctx)
		}
	}
}

// Over 在分出勝負且結算完成時關閉。
func (r *Room) Over() <-chan struct{} { return r.over }

// Join 訂閱房間。第一則訊息是 battle.snapshot；style 不存在時使用混合風格。
func (r *Room) Join(ctx context.Context, style string) (*Subscriber, error) {
	s := &Subscriber{ch: make(chan Message, subscriberBuffer)}
	err := r.do(ctx, func() {
		r.joined = true
		r.subs[s] = true
		r.sendSnapshot(s, style)
	})
	if err != nil {
		return nil, err
	}
	return s, nil
}

// SetStyle 切換 s 的戰報風格，並送出換成新風格的 battle.snapshot。
func (r *Room) SetStyle(ctx context.Context, s *Subscriber, style string) error {
	return r.do(ctx, func() {
		if r.subs[s] {
			r.sendSnapshot(s, style)
		}
	})
}

// Leave 取消訂閱。
func (r *Room) Leave(ctx context.Context, s *Subscriber) error {
	return r.do(ctx, func() {
		if r.subs[s] {
			r.drop(s)
		}
	})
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
			if e.ImpactTick == 0 { // 只有攻擊帶判定時間；防禦的前搖不顯示招式
				delete(r.acts, e.ActorID)
				continue
			}
			r.acts[e.ActorID] = Act{SkillID: e.SkillID, Name: r.actionName(e.SkillID), Telegraph: e.Telegraph, TargetID: e.TargetID}
		case combat.EventHit:
			if e.ActorID == playerID {
				r.hits++
			}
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
		r.send(s, Message{Type: TypeEvents, Data: r.update(fighters, s.narrator.Narrate(events))})
	}
}

// finish 結算分出勝負的戰鬥。連線中斷不取消保存。
func (r *Room) finish(ctx context.Context, victory bool) {
	if r.settle == nil {
		return
	}
	result := Result{Victory: victory, Hits: r.hits}
	if victory {
		result.Reward = combat.RollReward([]content.Monster{r.opponent}, r.rng)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	s, err := r.settle(ctx, result)
	if err != nil {
		slog.Error("戰鬥結算失敗", "result", result, "error", err)
		s = Settlement{}
	}
	s.Saved = err == nil
	r.settlement = &s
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
		Update: r.update(r.states(), s.narrator.Narrate(r.events)),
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

func (r *Room) drop(s *Subscriber) {
	delete(r.subs, s)
	close(s.ch)
}

func (r *Room) update(fighters []Fighter, lines []narrate.Line) Update {
	winner, ended := r.battle.Outcome()
	u := Update{
		Settlement: r.settlement,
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

func (r *Room) actionName(skillID string) string {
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
