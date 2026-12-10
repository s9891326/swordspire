package combat

import (
	"slices"
)

// Step 推進一個 tick 並回傳這個 tick 發生的事件，依序處理：
//
//  1. 處理到期的階段：硬直、破綻與暈眩結束、防禦架勢生效、防禦窗口關閉。
//     接著依進場順序結算狀態異常的持續傷害與到期。
//     接著到達狂暴時限的怪物狂暴，再發動到期的假動作與變招。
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
	events = append(events, b.playTricks()...)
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
		// 只有帶花招的招式才取亂數。
		if t := actor.trickOf(next.skillID); t != nil && b.rng.Float64() < t.Chance {
			actor.action.trick = t
		}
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
