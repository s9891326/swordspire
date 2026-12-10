package combat

// Trick 是招式的花招（BOS-09）：出招時有 Chance 的機率帶花招，在第一段判定前 Lead tick 發動。
// Into 為空是假動作：收招、不造成傷害，立刻可以再出招。
// 否則是變招：改出 Into，從發動的 tick 起重新跑完整前搖。
type Trick struct {
	Chance float64 // 大於 0、不超過 1
	Lead   Tick    // 至少 1
	Into   string  // 同一參戰者的另一個劍技
}

// trickOf 回傳目前招式組中 skillID 的花招，沒有時為 nil。
func (f *fighter) trickOf(skillID string) *Trick {
	for _, m := range f.Moves {
		if m.SkillID == skillID {
			return m.Trick
		}
	}
	return nil
}

// playTricks 發動到期的花招。前搖已被打斷或中止的不發動；
// 變招的目標招式被部位破壞封鎖時，照原招打完。
func (b *Battle) playTricks() []Event {
	var events []Event
	for _, f := range b.order {
		t := f.action.trick
		if t == nil || f.Phase != PhaseWindup || f.PhaseEnd-b.tick > t.Lead {
			continue
		}
		f.action.trick = nil
		if t.Into == "" {
			events = append(events, f.event(b.tick, EventFeinted, f.TargetID))
			f.action.recovery = 0
			events = append(events, b.recover(f)...)
			continue
		}
		skill, ok := f.skill(t.Into)
		enemies := b.opponents(f)
		if !ok || f.sealed(t.Into) || len(enemies) == 0 {
			continue
		}
		next := Command{ActorID: f.ID, Kind: CommandSkill, SkillID: t.Into}
		if !skill.Attack.Area {
			// 原招是單體且目標還站著就沿用，否則重新挑。
			if target := b.byID[f.TargetID]; target != nil && target.Phase != PhaseDefeated {
				next.TargetID = target.ID
			} else {
				next.TargetID = b.aim(f, enemies).ID
			}
		}
		events = append(events, f.event(b.tick, EventShifted, next.TargetID))
		f.Phase = PhaseReady
		delete(f.readyAt, t.Into) // 變招不受冷卻限制
		events = append(events, b.accept(next)...)
		f.action.trick = nil // 變出來的招不再帶花招
	}
	return events
}
