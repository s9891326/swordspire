package battle

import "github.com/s9891326/swordspire/internal/combat"

// Strike.Outcome 的值。
const (
	strikeHit     = "hit"
	strikeParried = "parried"
	strikeDodged  = "dodged"
)

// strikes 記錄每位參戰者最近一次有判定結果的攻擊。
type strikes struct {
	last  map[string]Strike
	fresh map[string]bool // 已開始新的攻擊、還沒有任何判定結果
}

func newStrikes() strikes {
	return strikes{last: map[string]Strike{}, fresh: map[string]bool{}}
}

// started 標記 actor 開始一次新的攻擊；上一次的結果保留到這次有判定為止。
func (s strikes) started(actor string) { s.fresh[actor] = true }

// resolved 併入一段判定；name 是這次攻擊的名稱。
func (s strikes) resolved(e combat.Event, name string) {
	outcome, damage := strikeHit, e.Damage
	switch e.Kind {
	case combat.EventParried:
		outcome, damage = strikeParried, 0
	case combat.EventDodged:
		outcome, damage = strikeDodged, 0
	}
	last, ok := s.last[e.ActorID]
	if !ok || s.fresh[e.ActorID] {
		s.fresh[e.ActorID] = false
		s.last[e.ActorID] = Strike{Name: name, TargetID: e.TargetID, Damage: damage, Outcome: outcome}
		return
	}
	if last.TargetID != e.TargetID {
		last.TargetID = ""
	}
	last.Damage += damage
	if outcome == strikeHit {
		last.Outcome = strikeHit
	}
	s.last[e.ActorID] = last
}

// of 回傳 actor 最近一次攻擊的副本；還沒出手時為 nil。
func (s strikes) of(actor string) *Strike {
	last, ok := s.last[actor]
	if !ok {
		return nil
	}
	return &last
}
