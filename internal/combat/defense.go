package combat

import (
	"errors"
	"fmt"
	"math"

	"github.com/s9891326/swordspire/internal/content"
)

// Reaction 是有時間窗口的防禦動作（迴避、招架）。
// 在 tick t 接受指令時，窗口涵蓋 t+Windup 到 t+Windup+Window-1，之後進入硬直。
type Reaction struct {
	Windup   Tick // 下指令到窗口開啟的時間，至少 1
	Window   Tick // 窗口長度，至少 1
	Recovery Tick // 窗口結束（招架成功時為該判定）後到可行動的時間
	SPCost   int
}

// Block 是可持續維持的格擋架勢。
type Block struct {
	Windup           Tick    // 下指令到架勢生效的時間，至少 1
	Recovery         Tick    // 主動解除後的硬直
	DamageMultiplier float64 // 格擋時承受傷害的倍率，大於 0、不超過 1
	SPDrain          int     // 維持架勢時每 10 tick 消耗的 SP，至少 1
	SPPerHit         int     // 每擋下一段判定額外消耗的 SP
	BreakRecovery    Tick    // 破防後的硬直，至少 1
}

// Defenses 是參戰者能用的防禦動作；nil 表示不能使用。
type Defenses struct {
	Dodge *Reaction
	Parry *Reaction
	Block *Block
}

// DefensesFromContent 將資料檔的防禦數值轉成引擎使用的定義。
func DefensesFromContent(r content.CombatRules) Defenses {
	reaction := func(c content.Reaction) *Reaction {
		return &Reaction{Windup: Tick(c.Windup), Window: Tick(c.Window), Recovery: Tick(c.Recovery), SPCost: c.SPCost}
	}
	return Defenses{
		Dodge: reaction(r.Dodge),
		Parry: reaction(r.Parry),
		Block: &Block{
			Windup:           Tick(r.Block.Windup),
			Recovery:         Tick(r.Block.Recovery),
			DamageMultiplier: r.Block.DamageMultiplier,
			SPDrain:          r.Block.SPDrain,
			SPPerHit:         r.Block.SPPerHit,
			BreakRecovery:    Tick(r.Block.BreakRecovery),
		},
	}
}

// clone 複製定義，讓呼叫端之後的修改不影響戰鬥。
func (d Defenses) clone() Defenses {
	return Defenses{Dodge: clonePointer(d.Dodge), Parry: clonePointer(d.Parry), Block: clonePointer(d.Block)}
}

func clonePointer[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func (d Defenses) validate() error {
	if d.Dodge != nil {
		if err := d.Dodge.validate(); err != nil {
			return fmt.Errorf("迴避：%w", err)
		}
	}
	if d.Parry != nil {
		if err := d.Parry.validate(); err != nil {
			return fmt.Errorf("招架：%w", err)
		}
	}
	if d.Block != nil {
		if err := d.Block.validate(); err != nil {
			return fmt.Errorf("格擋：%w", err)
		}
	}
	return nil
}

func (r Reaction) validate() error {
	switch {
	case r.Windup < 1 || r.Window < 1:
		return errors.New("前搖與窗口必須至少 1 tick")
	case r.Recovery < 0 || r.SPCost < 0:
		return errors.New("硬直與 SP 消耗不可為負")
	}
	return nil
}

func (b Block) validate() error {
	switch {
	case b.Windup < 1 || b.BreakRecovery < 1:
		return errors.New("前搖與破防硬直必須至少 1 tick")
	case b.Recovery < 0 || b.SPPerHit < 0:
		return errors.New("硬直與每次命中的 SP 消耗不可為負")
	case b.SPDrain < 1:
		return errors.New("SP 持續消耗必須至少為 1")
	case !within(b.DamageMultiplier, 0, 1) || b.DamageMultiplier == 0:
		return errors.New("格擋傷害倍率必須大於 0、不超過 1")
	}
	return nil
}

// acceptDefense 處理迴避、招架、格擋指令。行動者必須存活。
func (b *Battle) acceptDefense(actor *fighter, e Event) Event {
	next := action{kind: e.Command}
	var windup Tick
	var cost, need int // 接受時扣除的 SP，以及施放所需的最低 SP
	var reaction *Reaction
	switch e.Command {
	case CommandDodge:
		reaction = actor.Defenses.Dodge
	case CommandParry:
		reaction = actor.Defenses.Parry
	}
	switch block := actor.Defenses.Block; {
	case reaction != nil && !actor.has(content.StatusParalysis):
		windup, next.window, next.recovery = reaction.Windup, reaction.Window, reaction.Recovery
		cost, need = reaction.SPCost, reaction.SPCost
	case e.Command == CommandBlock && block != nil:
		windup, next.recovery = block.Windup, block.Recovery
		need = 1
	default:
		e.Reason = RejectUnavailable
		return e
	}

	switch {
	case actor.Phase != PhaseReady:
		e.Reason = RejectBusy
	case actor.SP < need:
		e.Reason = RejectNoSP
	default:
		e.Kind = EventActionStarted
		actor.SP -= cost
		actor.action = next
		actor.Phase = PhaseWindup
		actor.PhaseEnd = b.tick + windup
	}
	return e
}

// release 解除生效中的格擋架勢。
func (b *Battle) release(actor *fighter, e Event) []Event {
	if !actor.guarding(CommandBlock) {
		e.Reason = RejectNotBlocking
		return []Event{e}
	}
	e.Kind = EventGuardReleased
	return append([]Event{e}, b.recover(actor)...)
}

// expire 處理本 tick 到期的階段：硬直與破綻結束、防禦架勢生效、防禦窗口關閉。
func (b *Battle) expire(f *fighter) []Event {
	if f.PhaseEnd > b.tick {
		return nil
	}
	switch f.Phase {
	case PhaseRecovery, PhaseBroken:
		return []Event{b.ready(f)}
	case PhaseStunned:
		return b.clearStun(f, CauseExpired)
	case PhaseWindup:
		if f.action.kind.defensive() {
			f.Phase = PhaseGuard
			f.PhaseEnd = 0 // 格擋沒有結束時間
			if f.action.kind != CommandBlock {
				f.PhaseEnd = b.tick + f.action.window
			}
		}
	case PhaseGuard:
		if f.action.kind != CommandBlock {
			return b.recover(f)
		}
	}
	return nil
}

// guarding 回報 f 是否正以指定的防禦動作應對攻擊。
func (f *fighter) guarding(kind CommandKind) bool {
	return f.Phase == PhaseGuard && f.action.kind == kind
}

// boosted 回報 f 在 tick 這一刻是否享有招架後的攻擊提升。
func (f *fighter) boosted(tick Tick) bool {
	return f.ParryBoost != nil && f.boostedUntil > 0 && tick <= f.boostedUntil
}

// parry 讓 actor 的攻擊被 target 招架：取消剩餘段數並進入破綻。
func (b *Battle) parry(actor, target *fighter) []Event {
	// 招架者的窗口到本 tick 所有判定結束後才關閉。
	target.parried = true
	if boost := target.ParryBoost; boost != nil {
		target.boostedUntil = b.tick + boost.Duration
	}
	actor.addThreat(target.ID, b.rules.ParryThreat)
	// 同一 tick 內已被擊敗的攻擊者不處理。
	if actor.Phase == PhaseDefeated {
		return nil
	}
	end := b.tick + b.rules.BreakDuration + target.BreakBonus
	// 多人招架同一次攻擊時只有一次破綻，長度取最長者。
	if actor.Phase == PhaseBroken {
		actor.parriers = append(actor.parriers, target)
		actor.PhaseEnd = max(actor.PhaseEnd, end)
		return nil
	}
	actor.Phase = PhaseBroken
	actor.chain = chain{}
	actor.PhaseEnd = end
	actor.TargetID = ""
	actor.brokenAt, actor.parriers, actor.switched = b.tick, []*fighter{target}, false
	return []Event{{Tick: b.tick, Kind: EventBroken, ActorID: actor.ID, TargetID: target.ID}}
}

// blocked 套用格擋的減傷並扣除 SP，回傳實際傷害。
func (f *fighter) blocked(damage int) int {
	block := f.Defenses.Block
	f.SP = max(0, f.SP-block.SPPerHit)
	return max(1, int(math.Round(float64(damage)*block.DamageMultiplier)))
}

// drain 扣除一個 tick 的格擋消耗，SP 歸零時破防。
func (b *Battle) drain(f *fighter) []Event {
	block := f.Defenses.Block
	f.drainProgress += block.SPDrain
	f.SP = max(0, f.SP-f.drainProgress/spRegenPeriod)
	f.drainProgress %= spRegenPeriod
	if f.SP > 0 {
		return nil
	}
	f.drainProgress = 0
	f.action.recovery = block.BreakRecovery
	events := []Event{{Tick: b.tick, Kind: EventGuardBroken, ActorID: f.ID}}
	return append(events, b.recover(f)...)
}
