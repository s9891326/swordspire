package combat

import "math"

// Outcome 回報戰鬥是否已結束與勝方隊伍；同歸於盡時勝方為空。
func (b *Battle) Outcome() (winner string, ended bool) {
	return b.winner, b.ended
}

// finish 在有人倒地且存活的隊伍不超過一個時判定戰鬥結束，只判定一次。
func (b *Battle) finish() []Event {
	defeated := false
	alive := map[string]bool{}
	winner := ""
	for _, f := range b.order {
		if f.Phase == PhaseDefeated {
			defeated = true
			continue
		}
		alive[f.Team] = true
		winner = f.Team
	}
	if b.ended || !defeated || len(alive) > 1 {
		return nil
	}
	b.ended, b.winner = true, winner

	var events []Event
	for _, f := range b.order {
		// 只有勝方的角色會起身；同歸於盡時沒有勝方，無人起身。
		if f.Auto == nil || f.Team != winner || f.Phase != PhaseDefeated || b.rules.ReviveRatio == 0 {
			continue
		}
		hp := max(1, int(math.Round(float64(f.MaxHP)*b.rules.ReviveRatio)))
		f.State = State{HP: hp, SP: f.SP, Phase: PhaseReady}
		events = append(events, Event{Tick: b.tick, Kind: EventRevived, ActorID: f.ID, TargetHP: hp})
	}
	return append(events, Event{Tick: b.tick, Kind: EventBattleEnded, Team: winner})
}
