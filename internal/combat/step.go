package combat

import "slices"

// CommandKind 是指令種類。
type CommandKind string

// CommandBasicAttack 是普通攻擊。
const CommandBasicAttack CommandKind = "basic_attack"

// Command 是參戰者的意圖。
type Command struct {
	ActorID  string
	Kind     CommandKind
	TargetID string
}

// EventKind 是事件種類。
type EventKind string

// 引擎會送出的事件。
const (
	EventActionStarted   EventKind = "action_started"   // 指令被接受，開始前搖
	EventCommandRejected EventKind = "command_rejected" // 指令被拒絕，見 Reason
	EventHit             EventKind = "hit"              // 判定命中
	EventMissed          EventKind = "missed"           // 判定時目標已被擊敗
	EventDefeated        EventKind = "defeated"         // ActorID 的 HP 歸零
	EventReady           EventKind = "ready"            // 硬直結束，可行動
)

// RejectReason 是指令被拒絕的原因。
type RejectReason string

// 拒絕原因。
const (
	RejectUnknownActor   RejectReason = "unknown_actor"
	RejectUnknownCommand RejectReason = "unknown_command"
	RejectDefeated       RejectReason = "defeated"       // 行動者已被擊敗
	RejectBusy           RejectReason = "busy"           // 前搖或硬直中
	RejectInvalidTarget  RejectReason = "invalid_target" // 不存在、隊友（含自己）或已被擊敗
)

// Event 是引擎輸出的結構化事件；與事件種類無關的欄位為零值。
type Event struct {
	Tick     Tick
	Kind     EventKind
	ActorID  string
	TargetID string
	Command  CommandKind
	Reason   RejectReason
	Damage   int
	Critical bool
	Weakness bool
	TargetHP int // 命中後目標剩餘的 HP
}

// Step 推進一個 tick 並回傳這個 tick 發生的事件，依序處理：
//
//  1. 硬直到期者恢復可行動。
//  2. 依傳入順序處理指令。
//  3. 結算本 tick 到期的判定。同一 tick 的判定視為同時發生：
//     攻擊者即使在本 tick 被擊敗，判定仍然成立。
func (b *Battle) Step(commands ...Command) []Event {
	b.tick++
	var events []Event

	for _, f := range b.order {
		if f.Phase == PhaseRecovery && f.PhaseEnd <= b.tick {
			events = append(events, b.ready(f))
		}
	}
	for _, c := range commands {
		events = append(events, b.accept(c))
	}

	// 結算前先記下到期的判定：中途被擊敗會清掉狀態裡的目標。
	type strike struct{ actor, target *fighter }
	var due []strike
	for _, f := range b.order {
		if f.Phase == PhaseWindup && f.PhaseEnd <= b.tick {
			due = append(due, strike{actor: f, target: b.byID[f.TargetID]})
		}
	}
	for _, s := range due {
		events = append(events, b.resolve(s.actor, s.target)...)
	}
	return events
}

func (b *Battle) accept(c Command) Event {
	e := Event{Tick: b.tick, Kind: EventCommandRejected, ActorID: c.ActorID, TargetID: c.TargetID, Command: c.Kind}
	actor := b.byID[c.ActorID]
	target := b.byID[c.TargetID]
	switch {
	case actor == nil:
		e.Reason = RejectUnknownActor
	case actor.Phase == PhaseDefeated:
		e.Reason = RejectDefeated
	case c.Kind != CommandBasicAttack:
		e.Reason = RejectUnknownCommand
	case actor.Phase != PhaseReady:
		e.Reason = RejectBusy
	case target == nil || target.Team == actor.Team || target.Phase == PhaseDefeated:
		e.Reason = RejectInvalidTarget
	default:
		e.Kind = EventActionStarted
		actor.Phase = PhaseWindup
		actor.PhaseEnd = b.tick + actor.BasicAttack.Windup
		actor.TargetID = target.ID
	}
	return e
}

// resolve 結算一次到期的判定。
func (b *Battle) resolve(actor, target *fighter) []Event {
	e := Event{Tick: b.tick, Kind: EventMissed, ActorID: actor.ID, TargetID: target.ID, Command: CommandBasicAttack}
	var events []Event

	if target.HP > 0 {
		b.hit(actor, target, &e)
	}
	events = append(events, e)
	if e.Kind == EventHit && target.HP == 0 {
		target.State = State{SP: target.SP, Phase: PhaseDefeated}
		events = append(events, Event{Tick: b.tick, Kind: EventDefeated, ActorID: target.ID})
	}

	// 同一 tick 內已被擊敗的攻擊者不進入硬直。
	if actor.Phase == PhaseDefeated {
		return events
	}
	actor.Phase = PhaseRecovery
	actor.PhaseEnd = b.tick + actor.BasicAttack.Recovery
	actor.TargetID = ""
	if actor.BasicAttack.Recovery == 0 {
		events = append(events, b.ready(actor))
	}
	return events
}

// hit 擲骰、扣血並填入命中事件。每次命中固定依序取兩個亂數：暴擊、浮動。
func (b *Battle) hit(actor, target *fighter, e *Event) {
	in := DamageInput{
		WeaponAttack: actor.Attack,
		Strength:     actor.Strength,
		Multiplier:   actor.BasicAttack.Multiplier,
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
	if slices.Contains(target.Weaknesses, actor.BasicAttack.Type) {
		e.Weakness = true
		in.Affinity = b.rules.WeaknessMultiplier
	}

	e.Kind = EventHit
	e.Damage = Damage(in)
	target.HP = max(0, target.HP-e.Damage)
	e.TargetHP = target.HP
}

func (b *Battle) ready(f *fighter) Event {
	f.Phase = PhaseReady
	f.PhaseEnd = 0
	return Event{Tick: b.tick, Kind: EventReady, ActorID: f.ID}
}
