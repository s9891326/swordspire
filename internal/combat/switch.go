package combat

import "slices"

// switchable 回報 actor 這次命中 target 是否享有切換加成：target 的破綻始於先前的 tick
// （同一 tick 的判定視為同時發生），且 actor 是招架者的隊友而不是招架者。
func (b *Battle) switchable(actor, target *fighter) bool {
	if target.Phase != PhaseBroken || target.brokenAt >= b.tick || slices.Contains(target.parriers, actor) {
		return false
	}
	return slices.ContainsFunc(target.parriers, func(p *fighter) bool { return p.Team == actor.Team })
}

// takeOver 在一次破綻的第一次接手時讓招架者退下：target 對招架者的仇恨轉給 actor，
// 存活的招架者解除硬直並回復 SP。
func (b *Battle) takeOver(actor, target *fighter) []Event {
	if target.switched {
		return nil
	}
	target.switched = true
	var events []Event
	for _, p := range target.parriers {
		if p.Team != actor.Team {
			continue
		}
		target.addThreat(actor.ID, target.threat[p.ID])
		delete(target.threat, p.ID)
		if p.Phase == PhaseDefeated {
			continue
		}
		events = append(events, Event{Tick: b.tick, Kind: EventSwitched, ActorID: actor.ID, TargetID: p.ID})
		p.SP = min(p.MaxSP, p.SP+b.rules.SwitchSP)
		if p.SP == p.MaxSP {
			p.spProgress = 0
		}
		if p.Phase == PhaseRecovery {
			events = append(events, b.ready(p))
		}
	}
	return events
}
