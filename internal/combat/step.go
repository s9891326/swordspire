package combat

import (
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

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
	CommandItem        CommandKind = "item"         // 使用道具，需指定 ItemID
)

// defensive 回報是否為進入防禦架勢的指令。
func (k CommandKind) defensive() bool {
	return k == CommandDodge || k == CommandParry || k == CommandBlock
}

// Command 是參戰者的意圖。
type Command struct {
	ActorID  string
	Kind     CommandKind
	TargetID string // 用於攻擊與道具
	SkillID  string // 只用於 CommandSkill
	ItemID   string // 只用於 CommandItem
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
	EventFled            EventKind = "fled"             // ActorID 逃離戰鬥
	EventReady           EventKind = "ready"            // 硬直或破綻結束，可行動
	EventDodged          EventKind = "dodged"           // ActorID 的判定被 TargetID 迴避
	EventParried         EventKind = "parried"          // ActorID 的判定被 TargetID 招架
	EventBroken          EventKind = "broken"           // ActorID 因被 TargetID 招架而進入破綻
	EventGuardReleased   EventKind = "guard_released"   // ActorID 解除格擋
	EventGuardBroken     EventKind = "guard_broken"     // ActorID 的 SP 歸零而破防
	EventSwitched        EventKind = "switched"         // ActorID 接手招架者 TargetID
	EventModeChanged     EventKind = "mode_changed"     // ActorID 臨時改為 Mode
	EventPhaseChanged    EventKind = "phase_changed"    // ActorID 進入第 Phase 階段，台詞見 Line
	EventEnraged         EventKind = "enraged"          // ActorID 狂暴，台詞見 Line
	EventRevived         EventKind = "revived"          // ActorID 過關後起身，HP 為 TargetHP
	EventPartBroken      EventKind = "part_broken"      // ActorID 破壞了 TargetID 的部位 Part
	EventSummoned        EventKind = "summoned"         // ActorID 召喚了小怪 TargetID（MonsterID），HP 為 TargetHP
	EventStage           EventKind = "stage_event"      // 關卡間事件（StageEventID）；由戰鬥房間產生，引擎不輸出
	EventStageStarted    EventKind = "stage_started"    // 開始全塔序號 Floor 的關卡；由戰鬥房間產生，引擎不輸出
	EventLastHit         EventKind = "last_hit"         // ActorID 一擊擊倒了 TargetID，得到最後一擊獎勵
	EventItemUsed        EventKind = "item_used"        // ActorID 的道具對 TargetID 生效
	EventBattleEnded     EventKind = "battle_ended"     // 戰鬥結束，勝方是 Team
	EventStatusApplied   EventKind = "status_applied"   // ActorID 因 TargetID 陷入 Status
	EventStatusDamage    EventKind = "status_damage"    // ActorID 受到 TargetID 施加的 Status 傷害，HP 為 TargetHP
	EventStatusEnded     EventKind = "status_ended"     // ActorID 的 Status 結束，原因見 Cause
	EventWeaponBroken    EventKind = "weapon_broken"    // ActorID 的武器耐久歸零而碎裂，之後徒手戰鬥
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
	RejectUnknownItem    RejectReason = "unknown_item"   // 行動者沒有帶這種道具
	RejectNoItem         RejectReason = "no_item"        // 道具已用完
)

// Event 是引擎輸出的結構化事件；與事件種類無關的欄位為零值。
type Event struct {
	Tick     Tick
	Kind     EventKind
	ActorID  string
	TargetID string
	Command  CommandKind
	SkillID  string
	ItemID   string // 只用於使用道具的事件
	Healed   int    // 道具實際回復的 HP
	Reason   RejectReason
	Damage   int
	Critical bool
	Weakness bool
	Blocked  bool // 命中被格擋減傷
	Switch   bool // 命中享有切換加成
	TargetHP int  // 命中或道具生效後目標的 HP；起身事件為起身後的 HP
	// 以下只用於攻擊與道具的 EventActionStarted。
	ImpactTick Tick   // 第一段判定或道具生效的 tick
	Telegraph  string // 預兆文字
	Mode       Mode   // 只用於 EventModeChanged
	Team       string // 只用於 EventBattleEnded，同歸於盡時為空
	Phase      int    // 只用於 EventPhaseChanged，進入的階段（從 1 起算）
	Line       string // 只用於 EventPhaseChanged 與 EventEnraged 的台詞
	Part       string // 被破壞的部位名稱：EventPartBroken，以及部位破壞引發的 EventSummoned
	// Status 只用於狀態異常事件，Cause 只用於 EventStatusEnded。
	Status content.Status
	Cause  StatusCause
	// Combo 表示 EventActionStarted 是接續連擊。
	Combo bool
	// MonsterID 只用於 EventSummoned，是被召喚的怪物的資料 ID。
	MonsterID string
	// Floor 只用於 EventStageStarted。
	Floor int
	// StageEventID 只用於 EventStage，是關卡間事件的資料 ID。
	StageEventID string
}

// Step 推進一個 tick 並回傳這個 tick 發生的事件，依序處理：
//
//  1. 處理到期的階段：硬直、破綻與暈眩結束、防禦架勢生效、防禦窗口關閉。
//     接著依進場順序結算狀態異常的持續傷害與到期。
//     接著到達狂暴時限的怪物狂暴。
//  2. 依傳入順序處理指令，接著依進場順序讓可行動的怪物 AI 下指令，
//     再依進場順序讓自動戰鬥角色下指令。攻擊被接受時，被指向的自動戰鬥角色立即決定防禦。
//  3. 結算本 tick 到期的判定。同一 tick 的判定視為同時發生：
//     攻擊者即使在本 tick 被擊敗，判定仍然成立，到期的判定也不會被打斷；
//     招架成功者擋下本 tick 對自己的所有判定。
//     範圍攻擊打中此時所有存活的敵人。
//     接著依進場順序讓到期的道具生效；同一 tick 倒地者的道具不生效。
//     招架者的隊友命中先前 tick 起破綻的敵人時享有切換加成。
//     本 tick 擲中的狀態異常在判定與道具之後才生效。
//  4. 到達逃跑時間仍存活的怪物逃離戰鬥。HP 降到門檻的怪物進入下一階段。某隊未倒地者只剩自動防禦時，改為自動戰鬥。
//  5. 依各人此時的階段回復 SP；格擋中改為消耗 SP，歸零即破防。
//  6. 有人倒地且存活的隊伍不超過一個時戰鬥結束：勝方倒地的角色起身，送出結束事件。
//
// 結束事件只送一次，呼叫端收到後應停止呼叫 Step。
func (b *Battle) Step(commands ...Command) []Event {
	b.tick++
	var events []Event

	for _, f := range b.order {
		events = append(events, b.expire(f)...)
	}
	for _, f := range b.order {
		events = append(events, b.suffer(f)...)
	}
	events = append(events, b.enrage()...)
	for _, c := range commands {
		events = append(events, b.accept(c)...)
	}
	for _, f := range b.order {
		if c, ok := b.decide(f); ok {
			events = append(events, b.accept(c)...)
		}
	}
	for _, f := range b.order {
		if c, ok := b.command(f); ok {
			events = append(events, b.accept(c)...)
		}
	}

	// 結算前先記下到期的判定：中途被擊敗會清掉狀態裡的目標。
	type strike struct {
		actor   *fighter
		targets []*fighter
	}
	var due []strike
	for _, f := range b.order {
		// 防禦的前搖在第 1 步就已結束，到期的前搖是攻擊或道具。
		if (f.Phase == PhaseWindup || f.Phase == PhaseActive) && f.PhaseEnd <= b.tick && f.action.kind != CommandItem {
			targets := []*fighter{b.byID[f.TargetID]}
			if f.action.attack.Area {
				targets = b.opponents(f)
			}
			due = append(due, strike{actor: f, targets: targets})
		}
	}
	for _, s := range due {
		events = append(events, b.resolve(s.actor, s.targets)...)
	}

	// 道具在所有判定之後生效，本 tick 剛起身的人不會被打中。
	for _, f := range b.order {
		if f.usingItem() && f.PhaseEnd <= b.tick {
			events = append(events, b.use(f)...)
		}
	}

	for _, f := range b.order {
		if f.parried {
			f.parried = false
			events = append(events, b.recover(f)...)
		}
	}

	events = append(events, b.afflict()...)
	events = append(events, b.dismiss()...)
	events = append(events, b.flee()...)
	events = append(events, b.advancePhases()...)
	events = append(events, b.switchModes()...)
	events = append(events, b.shatter()...)

	for _, f := range b.order {
		if f.guarding(CommandBlock) {
			events = append(events, b.drain(f)...)
			continue
		}
		b.regen(f)
	}
	return append(events, b.finish()...)
}

func (b *Battle) accept(c Command) []Event {
	e := Event{Tick: b.tick, Kind: EventCommandRejected, ActorID: c.ActorID, TargetID: c.TargetID, Command: c.Kind}
	switch c.Kind {
	case CommandSkill:
		e.SkillID = c.SkillID
	case CommandItem:
		e.ItemID = c.ItemID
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
	case c.Kind == CommandItem:
		return []Event{b.acceptItem(actor, e)}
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
		if actor.BasicAttack == (Attack{}) {
			e.Reason = RejectUnavailable
			return []Event{e}
		}
		next.attack = actor.BasicAttack
	case CommandSkill:
		var ok bool
		if skill, ok = actor.skill(c.SkillID); !ok {
			e.Reason = RejectUnknownSkill
			return []Event{e}
		}
		next.skillID, next.attack = skill.ID, skill.Attack
	default:
		e.Reason = RejectUnknownCommand
		return []Event{e}
	}

	// 範圍攻擊不鎖定目標，忽略指令帶的 TargetID。
	if next.attack.Area {
		e.TargetID = ""
	}
	target := b.byID[e.TargetID]
	combo := b.comboable(actor, skill)
	switch {
	case actor.Phase != PhaseReady && (!combo || actor.Phase != PhaseRecovery):
		e.Reason = RejectBusy
	case !next.attack.Area && (target == nil || target.Team == actor.Team || target.Phase == PhaseDefeated),
		next.attack.Area && len(b.opponents(actor)) == 0:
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
			actor.usedAt[next.skillID] = b.tick
		}
		next.attack.Windup = b.windup(actor, next.attack.Windup, combo)
		e.Combo = combo
		if c.Kind == CommandSkill {
			b.wear(actor, &skill)
		} else {
			b.wear(actor, nil)
		}
		actor.chain = chain{}
		next.hitsLeft = max(1, next.attack.Hits)
		next.recovery = next.attack.Recovery
		actor.action = next
		actor.Phase = PhaseWindup
		actor.PhaseEnd = b.tick + next.attack.Windup
		actor.TargetID = e.TargetID
		e.ImpactTick = actor.PhaseEnd
		e.Telegraph = skill.Telegraph
		actor.seq++
		b.react(actor)
	}
	return []Event{e}
}

// resolve 結算 actor 一段到期的判定。targets 是單體攻擊鎖定的目標，或範圍攻擊打到的所有敵人。
func (b *Battle) resolve(actor *fighter, targets []*fighter) []Event {
	if actor.action.attack.SummonID != "" {
		if actor.Phase == PhaseDefeated { // 同一 tick 被擊倒的召喚者不再召喚
			return nil
		}
		return b.summon(actor)
	}

	var events []Event
	if len(targets) == 0 { // 範圍內已沒有敵人
		events = append(events, actor.event(b.tick, EventMissed, ""))
	}
	parried := false
	for _, target := range targets {
		e := actor.event(b.tick, EventMissed, target.ID)
		switch {
		case target.HP == 0:
		case target.guarding(CommandDodge):
			e.Kind = EventDodged
		case target.guarding(CommandParry) && !actor.action.attack.Unparryable:
			e.Kind = EventParried
			parried = true
			events = append(events, e)
			events = append(events, b.parry(actor, target)...)
			continue
		default:
			if b.switchable(actor, target) {
				e.Switch = true
				events = append(events, b.takeOver(actor, target)...)
			}
			b.hit(actor, target, &e)
		}
		events = append(events, e)
		if e.Kind != EventHit {
			continue
		}
		events = append(events, b.wake(target)...)
		if !e.Blocked {
			b.rollInflict(actor, target)
		}
		if target.HP > 0 && len(target.parts) > 0 {
			events = append(events, b.damageParts(actor, target, e.Damage)...)
		}
		switch {
		case target.HP == 0:
			events = append(events, b.fell(target, actor.ID)...)
		// 本 tick 就要判定的動作已不算前搖。
		case target.Phase == PhaseWindup && target.PhaseEnd > b.tick && target.action.attack.Interruptible:
			events = append(events, target.event(b.tick, EventInterrupted, actor.ID))
			target.chain = chain{}
			events = append(events, b.recover(target)...)
		}
	}

	// 被招架的攻擊取消剩餘段數；同一 tick 內已被擊敗的攻擊者不再有後續階段。
	if parried || actor.Phase == PhaseDefeated || actor.Phase == PhaseStunned {
		return events
	}
	actor.action.hitsLeft--
	var remaining bool // 下一段是否還有對象
	if actor.action.attack.Area {
		remaining = len(b.opponents(actor)) > 0
	} else {
		remaining = targets[0].HP > 0
	}
	if actor.action.hitsLeft > 0 && remaining {
		actor.Phase = PhaseActive
		actor.PhaseEnd = b.tick + actor.action.attack.HitInterval
		return events
	}
	if id := actor.action.skillID; id != "" {
		actor.chain = chain{skillID: id, end: b.tick + actor.action.recovery}
	}
	return append(events, b.recover(actor)...)
}

// fell 讓 HP 歸零的 f 倒地；killer 是造成最後傷害的參戰者。
func (b *Battle) fell(f *fighter, killer string) []Event {
	f.State = State{SP: f.SP, Phase: PhaseDefeated}
	f.killer = killer
	f.chain = chain{}
	clear(f.ailments)
	events := []Event{{Tick: b.tick, Kind: EventDefeated, ActorID: f.ID}}
	if f.LastHit {
		events = append(events, Event{Tick: b.tick, Kind: EventLastHit, ActorID: killer, TargetID: f.ID})
	}
	return events
}

// opponents 依進場順序回傳 f 所有存活的敵人。
func (b *Battle) opponents(f *fighter) []*fighter {
	var out []*fighter
	for _, other := range b.order {
		if other.Team != f.Team && other.Phase != PhaseDefeated {
			out = append(out, other)
		}
	}
	return out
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
	return Event{Tick: tick, Kind: kind, ActorID: f.ID, TargetID: targetID, Command: f.action.kind, SkillID: f.action.skillID, ItemID: f.action.itemID}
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
	if e.Switch {
		in.Break = b.rules.SwitchMultiplier
	}
	if actor.enraged {
		in.Multiplier *= actor.Enrage.Multiplier
	}
	if actor.action.skillID != "" {
		in.Multiplier *= actor.weakened(actor.action.skillID)
	}

	if actor.boosted(b.tick) {
		in.Multiplier *= 1 + actor.ParryBoost.Ratio
	}
	if b.rng.Float64() < b.rules.CriticalChance+actor.CriticalBonus {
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
	if target.guarding(CommandBlock) && !actor.action.attack.Unblockable {
		e.Blocked = true
		e.Damage = target.blocked(e.Damage)
	}
	target.addThreat(actor.ID, min(e.Damage, target.HP))
	target.HP = max(0, target.HP-e.Damage)
	e.TargetHP = target.HP
}

func (b *Battle) ready(f *fighter) Event {
	f.Phase = PhaseReady
	f.PhaseEnd = 0
	return Event{Tick: b.tick, Kind: EventReady, ActorID: f.ID}
}
