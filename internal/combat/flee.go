package combat

// flee 讓到達逃跑時間仍存活的怪物逃離戰鬥。逃跑排在判定之後：當個 tick 的致命一擊仍算擊倒。
// 逃跑者之後視同倒地（不能被指定，也不阻止分出勝負），但沒有擊倒者，也不送倒地事件。
func (b *Battle) flee() []Event {
	var events []Event
	for _, f := range b.order {
		if f.FleeAfter == 0 || f.Phase == PhaseDefeated || b.tick < f.FleeAfter {
			continue
		}
		f.State = State{SP: f.SP, Phase: PhaseDefeated}
		f.fled = true
		f.chain = chain{}
		clear(f.ailments)
		events = append(events, Event{Tick: b.tick, Kind: EventFled, ActorID: f.ID})
	}
	return events
}

// Fled 回報指定參戰者是否已逃離戰鬥。
func (b *Battle) Fled(id string) bool {
	f, ok := b.byID[id]
	return ok && f.fled
}
