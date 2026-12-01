package combat

import "slices"

// CommandKind 是指令種類。
type CommandKind string

// 指令種類。
const (
	CommandBasicAttack CommandKind = "basic_attack" // 普通攻擊，不耗 SP
	CommandSkill       CommandKind = "skill"        // 劍技，需指定 SkillID
	CommandDodge       CommandKind = "dodge"        // 迴避
	CommandParry       CommandKind = "parry"        // 招架
	CommandBlock       CommandKind = "block"        // 舉起格擋架勢
	CommandRelease     CommandKind = "release"      // 解除格擋架勢
)

// defensive 回報是否為進入防禦架勢的指令。
func (k CommandKind) defensive() bool {
	return k == CommandDodge || k == CommandParry || k == CommandBlock
}

// Command 是參戰者的意圖。
type Command struct {
	ActorID  string
	Kind     CommandKind
	TargetID string // 只用於攻擊
	SkillID  string // 只用於 CommandSkill
}

// EventKind 是事件種類。
type EventKind string

// 引擎會送出的事件。
const (
	EventActionStarted   EventKind = "action_started"   // 指令被接受，開始前搖
	EventCommandRejected EventKind = "command_rejected" // 指令被拒絕，見 Reason
	EventHit             EventKind = "hit"              // 判定命中
	EventMissed          EventKind = "missed"           // 判定時目標已被擊敗
	EventInterrupted     EventKind = "interrupted"      // ActorID 的前搖被 TargetID 打斷
	EventDefeated        EventKind = "defeated"         // ActorID 的 HP 歸零
	EventReady           EventKind = "ready"            // 硬直或破綻結束，可行動
	EventDodged          EventKind = "dodged"           // ActorID 的判定被 TargetID 迴避
	EventParried         EventKind = "parried"          // ActorID 的判定被 TargetID 招架
	EventBroken          EventKind = "broken"           // ActorID 因被 TargetID 招架而進入破綻
	EventGuardReleased   EventKind = "guard_released"   // ActorID 解除格擋
	EventGuardBroken     EventKind = "guard_broken"     // ActorID 的 SP 歸零而破防
)

// RejectReason 是指令被拒絕的原因。
type RejectReason string

// 拒絕原因。
const (
	RejectUnknownActor   RejectReason = "unknown_actor"
	RejectUnknownCommand RejectReason = "unknown_command"
	RejectUnknownSkill   RejectReason = "unknown_skill"  // 行動者沒有這個劍技
	RejectDefeated       RejectReason = "defeated"       // 行動者已被擊敗
	RejectBusy           RejectReason = "busy"           // 不是可行動狀態
	RejectInvalidTarget  RejectReason = "invalid_target" // 不存在、隊友（含自己）或已被擊敗
	RejectCooldown       RejectReason = "cooldown"       // 劍技冷卻中
	RejectNoSP           RejectReason = "no_sp"          // SP 不足
	RejectUnavailable    RejectReason = "unavailable"    // 行動者不能使用這個防禦動作
	RejectNotBlocking    RejectReason = "not_blocking"   // 沒有生效中的格擋架勢
)

// Event 是引擎輸出的結構化事件；與事件種類無關的欄位為零值。
type Event struct {
	Tick     Tick
	Kind     EventKind
	ActorID  string
	TargetID string
	Command  CommandKind
	SkillID  string
	Reason   RejectReason
	Damage   int
	Critical bool
	Weakness bool
	Blocked  bool // 命中被格擋減傷
	TargetHP int  // 命中後目標剩餘的 HP
}

// Step 推進一個 tick 並回傳這個 tick 發生的事件，依序處理：
//
//  1. 處理到期的階段：硬直與破綻結束、防禦架勢生效、防禦窗口關閉。
//  2. 依傳入順序處理指令。
//  3. 結算本 tick 到期的判定。同一 tick 的判定視為同時發生：
//     攻擊者即使在本 tick 被擊敗，判定仍然成立，到期的判定也不會被打斷；
//     招架成功者擋下本 tick 對自己的所有判定。
//  4. 依各人此時的階段回復 SP；格擋中改為消耗 SP，歸零即破防。
func (b *Battle) Step(commands ...Command) []Event {
	b.tick++
	var events []Event

	for _, f := range b.order {
		events = append(events, b.expire(f)...)
	}
	for _, c := range commands {
		events = append(events, b.accept(c)...)
	}

	// 結算前先記下到期的判定：中途被擊敗會清掉狀態裡的目標。
	type strike struct{ actor, target *fighter }
	var due []strike
	for _, f := range b.order {
		// 防禦的前搖在第 1 步就已結束，到期的前搖一定是攻擊。
		if (f.Phase == PhaseWindup || f.Phase == PhaseActive) && f.PhaseEnd <= b.tick {
			due = append(due, strike{actor: f, target: b.byID[f.TargetID]})
		}
	}
	for _, s := range due {
		events = append(events, b.resolve(s.actor, s.target)...)
	}

	for _, f := range b.order {
		if f.parried {
			f.parried = false
			events = append(events, b.recover(f)...)
		}
	}

	for _, f := range b.order {
		if f.guarding(CommandBlock) {
			events = append(events, b.drain(f)...)
			continue
		}
		b.regen(f)
	}
	return events
}

func (b *Battle) accept(c Command) []Event {
	e := Event{Tick: b.tick, Kind: EventCommandRejected, ActorID: c.ActorID, TargetID: c.TargetID, Command: c.Kind}
	if c.Kind == CommandSkill {
		e.SkillID = c.SkillID
	}
	actor := b.byID[c.ActorID]
	switch {
	case actor == nil:
		e.Reason = RejectUnknownActor
		return []Event{e}
	case actor.Phase == PhaseDefeated:
		e.Reason = RejectDefeated
		return []Event{e}
	}

	switch {
	case c.Kind.defensive():
		e.TargetID = ""
		return []Event{b.acceptDefense(actor, e)}
	case c.Kind == CommandRelease:
		e.TargetID = ""
		return b.release(actor, e)
	}

	var skill Skill // 普通攻擊沒有 SP 消耗與冷卻，維持零值
	next := action{kind: c.Kind}
	switch c.Kind {
	case CommandBasicAttack:
		next.attack = actor.BasicAttack
	case CommandSkill:
		i := slices.IndexFunc(actor.Skills, func(s Skill) bool { return s.ID == c.SkillID })
		if i < 0 {
			e.Reason = RejectUnknownSkill
			return []Event{e}
		}
		skill = actor.Skills[i]
		next.skillID, next.attack = skill.ID, skill.Attack
	default:
		e.Reason = RejectUnknownCommand
		return []Event{e}
	}

	target := b.byID[c.TargetID]
	switch {
	case actor.Phase != PhaseReady:
		e.Reason = RejectBusy
	case target == nil || target.Team == actor.Team || target.Phase == PhaseDefeated:
		e.Reason = RejectInvalidTarget
	case b.tick < actor.readyAt[next.skillID]:
		e.Reason = RejectCooldown
	case actor.SP < skill.SPCost:
		e.Reason = RejectNoSP
	default:
		e.Kind = EventActionStarted
		// 代價在指令被接受時就付出，之後被打斷也不退還。
		actor.SP -= skill.SPCost
		if next.skillID != "" {
			actor.readyAt[next.skillID] = b.tick + skill.Cooldown
		}
		next.hitsLeft = max(1, next.attack.Hits)
		next.recovery = next.attack.Recovery
		actor.action = next
		actor.Phase = PhaseWindup
		actor.PhaseEnd = b.tick + next.attack.Windup
		actor.TargetID = target.ID
	}
	return []Event{e}
}

// resolve 結算一段到期的判定。
func (b *Battle) resolve(actor, target *fighter) []Event {
	e := actor.event(b.tick, EventMissed, target.ID)
	switch {
	case target.HP == 0:
	case target.guarding(CommandDodge):
		e.Kind = EventDodged
	case target.guarding(CommandParry):
		e.Kind = EventParried
		return append([]Event{e}, b.parry(actor, target)...)
	default:
		b.hit(actor, target, &e)
	}
	events := []Event{e}
	if e.Kind == EventHit {
		switch {
		case target.HP == 0:
			target.State = State{SP: target.SP, Phase: PhaseDefeated}
			events = append(events, Event{Tick: b.tick, Kind: EventDefeated, ActorID: target.ID})
		// 本 tick 就要判定的動作已不算前搖。
		case target.Phase == PhaseWindup && target.PhaseEnd > b.tick && target.action.attack.Interruptible:
			events = append(events, target.event(b.tick, EventInterrupted, actor.ID))
			events = append(events, b.recover(target)...)
		}
	}

	// 同一 tick 內已被擊敗的攻擊者不再有後續階段。
	if actor.Phase == PhaseDefeated {
		return events
	}
	actor.action.hitsLeft--
	if actor.action.hitsLeft > 0 && target.HP > 0 {
		actor.Phase = PhaseActive
		actor.PhaseEnd = b.tick + actor.action.attack.HitInterval
		return events
	}
	return append(events, b.recover(actor)...)
}

// recover 結束 f 目前的動作並進入硬直。
func (b *Battle) recover(f *fighter) []Event {
	f.Phase = PhaseRecovery
	f.PhaseEnd = b.tick + f.action.recovery
	f.TargetID = ""
	if f.action.recovery == 0 {
		return []Event{b.ready(f)}
	}
	return nil
}

// event 建立一個描述 f 目前動作的事件。
func (f *fighter) event(tick Tick, kind EventKind, targetID string) Event {
	return Event{Tick: tick, Kind: kind, ActorID: f.ID, TargetID: targetID, Command: f.action.kind, SkillID: f.action.skillID}
}

// hit 擲骰、扣血並填入命中事件。每次命中固定依序取兩個亂數：暴擊、浮動。
func (b *Battle) hit(actor, target *fighter, e *Event) {
	in := DamageInput{
		WeaponAttack: actor.Attack,
		Strength:     actor.Strength,
		Multiplier:   actor.action.attack.Multiplier,
		Affinity:     1,
		Break:        1,
		Critical:     1,
		Defense:      target.Defense,
	}
	if b.rng.Float64() < b.rules.CriticalChance {
		e.Critical = true
		in.Critical = b.rules.CriticalMultiplier
	}
	in.Variance = b.rules.VarianceMin + float64(b.rng.Float64()*(b.rules.VarianceMax-b.rules.VarianceMin))
	if slices.Contains(target.Weaknesses, actor.action.attack.Type) {
		e.Weakness = true
		in.Affinity = b.rules.WeaknessMultiplier
	}

	e.Kind = EventHit
	e.Damage = Damage(in)
	if target.guarding(CommandBlock) {
		e.Blocked = true
		e.Damage = target.blocked(e.Damage)
	}
	target.HP = max(0, target.HP-e.Damage)
	e.TargetHP = target.HP
}

func (b *Battle) ready(f *fighter) Event {
	f.Phase = PhaseReady
	f.PhaseEnd = 0
	return Event{Tick: b.tick, Kind: EventReady, ActorID: f.ID}
}
