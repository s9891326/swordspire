package combat

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// StatusCause 是狀態異常結束的原因。
type StatusCause string

// 結束原因。
const (
	CauseExpired StatusCause = "expired" // 持續時間結束
	CauseCured   StatusCause = "cured"   // 道具解除
	CauseWoken   StatusCause = "woken"   // 暈眩中受到打擊而清醒
)

// ailment 是一種進行中的狀態異常；until 為 0 表示沒有。
type ailment struct {
	since, until Tick
	next         Tick // 下一次持續傷害的 tick
	damage       int  // 每次持續傷害
	source       string
}

// affliction 是等待生效的狀態異常。
type affliction struct {
	source, target *fighter
	status         content.Status
}

// has 回報 f 是否處於狀態 s。
func (f *fighter) has(s content.Status) bool {
	i := slices.Index(content.Statuses, s)
	return i >= 0 && f.ailments[i].until > 0
}

func (f *fighter) ailment(s content.Status) *ailment {
	return &f.ailments[slices.Index(content.Statuses, s)]
}

// Statuses 依 content.Statuses 的順序回傳參戰者目前的狀態異常。
func (b *Battle) Statuses(id string) []content.Status {
	f, ok := b.byID[id]
	if !ok {
		return nil
	}
	var out []content.Status
	for _, s := range content.Statuses {
		if f.has(s) {
			out = append(out, s)
		}
	}
	return out
}

func (r Rules) duration(s content.Status) Tick {
	switch s {
	case content.StatusPoison:
		return Tick(r.Status.Poison.Duration)
	case content.StatusBleed:
		return Tick(r.Status.Bleed.Duration)
	case content.StatusParalysis:
		return Tick(r.Status.Paralysis.Duration)
	case content.StatusStun:
		return Tick(r.Status.Stun.Duration)
	}
	return 0
}

func (r Rules) dot(s content.Status) (content.Dot, bool) {
	switch s {
	case content.StatusPoison:
		return r.Status.Poison, true
	case content.StatusBleed:
		return r.Status.Bleed, true
	}
	return content.Dot{}, false
}

func (r Rules) validateStatus() error {
	for _, d := range []content.Dot{r.Status.Poison, r.Status.Bleed} {
		if d.Duration < 0 || d.Duration > 0 && (d.Interval < 1 || !(d.DamageRatio > 0)) {
			return errors.New("持續傷害的時間不可為負，間隔至少 1、傷害比例大於 0")
		}
	}
	switch p, s := r.Status.Paralysis, r.Status.Stun; {
	case p.Duration < 0 || p.Duration > 0 && !(p.WindupMultiplier >= 1):
		return errors.New("麻痺時間不可為負，前搖倍率至少為 1")
	case s.Duration < 0 || s.Immunity < 0:
		return errors.New("暈眩與免疫時間不可為負")
	case r.Combo.Window < 0 || r.Combo.Window > 0 && !(r.Combo.WindupMultiplier > 0 && r.Combo.WindupMultiplier <= 1):
		return errors.New("連擊窗口不可為負，前搖倍率必須大於 0、不超過 1")
	}
	return nil
}

func (a Attack) validateInflict() error {
	switch {
	case a.Inflict == "":
		return nil
	case !slices.Contains(content.Statuses, a.Inflict):
		return fmt.Errorf("未知的狀態異常 %q", a.Inflict)
	case !within(a.InflictChance, 0, 1):
		return errors.New("狀態異常的機率必須介於 0 到 1")
	}
	return nil
}

// rollInflict 在命中時擲骰決定是否施加狀態異常；只有帶狀態且對目標可能生效的招式才取亂數。
func (b *Battle) rollInflict(actor, target *fighter) {
	s := actor.action.attack.Inflict
	if s == "" || target.HP == 0 || b.rules.duration(s) == 0 || slices.Contains(target.Immune, s) {
		return
	}
	if b.rng.Float64() < actor.action.attack.InflictChance {
		b.afflicting = append(b.afflicting, affliction{source: actor, target: target, status: s})
	}
}

// afflict 讓本 tick 擲中的狀態異常生效。重複施加會重新計時，持續傷害取較高者、節奏不變。
// 暈眩不影響破綻或暈眩中的目標，也不影響免疫期間的目標。
func (b *Battle) afflict() []Event {
	var events []Event
	for _, a := range b.afflicting {
		f := a.target
		if f.Phase == PhaseDefeated {
			continue
		}
		current := f.ailment(a.status)
		next := ailment{since: b.tick, until: b.tick + b.rules.duration(a.status), source: a.source.ID}
		if dot, ok := b.rules.dot(a.status); ok {
			next.damage = max(1, int(math.Round(float64(a.source.Attack+2*a.source.Strength)*dot.DamageRatio)))
			next.next = b.tick + Tick(dot.Interval)
			if current.until > 0 {
				next.next = current.next
				if current.damage > next.damage {
					next.damage, next.source = current.damage, current.source
				}
			}
		}
		if a.status == content.StatusStun {
			if f.Phase == PhaseBroken || f.Phase == PhaseStunned || b.tick < f.stunImmune {
				continue
			}
			f.Phase, f.PhaseEnd, f.TargetID = PhaseStunned, next.until, ""
			f.chain = chain{}
		}
		*current = next
		events = append(events, Event{Tick: b.tick, Kind: EventStatusApplied, ActorID: f.ID, TargetID: a.source.ID, Status: a.status})
	}
	b.afflicting = b.afflicting[:0]
	return events
}

// suffer 結算 f 本 tick 到期的持續傷害與狀態。暈眩的到期由階段處理。
func (b *Battle) suffer(f *fighter) []Event {
	var events []Event
	for _, s := range content.Statuses {
		a := f.ailment(s)
		if a.until == 0 || s == content.StatusStun {
			continue
		}
		if dot, ok := b.rules.dot(s); ok && a.next == b.tick && a.next <= a.until {
			a.next += Tick(dot.Interval)
			if source := b.byID[a.source]; source != nil {
				f.addThreat(source.ID, min(a.damage, f.HP))
			}
			f.HP = max(0, f.HP-a.damage)
			events = append(events, Event{Tick: b.tick, Kind: EventStatusDamage, ActorID: f.ID, TargetID: a.source, Status: s, Damage: a.damage, TargetHP: f.HP})
			if f.HP == 0 {
				return append(events, b.fell(f, a.source)...)
			}
		}
		if b.tick >= a.until {
			events = append(events, b.end(f, s, CauseExpired))
		}
	}
	return events
}

func (b *Battle) end(f *fighter, s content.Status, cause StatusCause) Event {
	*f.ailment(s) = ailment{}
	return Event{Tick: b.tick, Kind: EventStatusEnded, ActorID: f.ID, Status: s, Cause: cause}
}

// cure 解除 f 的狀態 s；沒有該狀態時不做事。
func (b *Battle) cure(f *fighter, s content.Status) []Event {
	if !f.has(s) {
		return nil
	}
	if s == content.StatusStun {
		return b.clearStun(f, CauseCured)
	}
	return []Event{b.end(f, s, CauseCured)}
}

// wake 讓暈眩中的 f 因受到打擊而清醒；暈眩生效的同一 tick 沒有判定，不會立刻清醒。
func (b *Battle) wake(f *fighter) []Event {
	if f.Phase != PhaseStunned || f.HP == 0 || f.ailment(content.StatusStun).since >= b.tick {
		return nil
	}
	return b.clearStun(f, CauseWoken)
}

// clearStun 結束暈眩，開始免疫期間並讓 f 可行動。
func (b *Battle) clearStun(f *fighter, cause StatusCause) []Event {
	f.stunImmune = b.tick + Tick(b.rules.Status.Stun.Immunity)
	e := b.end(f, content.StatusStun, cause)
	return []Event{e, b.ready(f)}
}
