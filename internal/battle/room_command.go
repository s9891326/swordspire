package battle

import (
	"context"

	"slices"

	"github.com/s9891326/swordspire/internal/combat"
)

// Subscribe 在 Run 之前訂閱房間，讓所有成員從第一個 tick 起一起觀看。
// 只能在呼叫 Run 之前、由單一 goroutine 呼叫；參數同 Join。
func (r *Room) Subscribe(player, style string) *Subscriber {
	s := newSubscriber(player)
	r.add(s, style)
	return s
}

// Join 訂閱進行中的房間，也用於斷線的角色接回。player 是觀看者的角色 ID，決定快照中的自己
// 與附上的結算。第一則訊息是 battle.snapshot；style 不存在時使用混合風格。
//
// 角色超過重連時限，或這趟已結束而角色沒有在結束前斷線時回傳 ErrGone。
func (r *Room) Join(ctx context.Context, player, style string) (*Subscriber, error) {
	s := newSubscriber(player)
	var joined bool
	err := r.call(ctx, func() {
		remaining, away := r.away[player]
		if joined = remaining > 0 || (!away && r.phase != PhaseOver); joined {
			r.add(s, style)
		}
	})
	if err != nil {
		return nil, err
	}
	if !joined {
		return nil, ErrGone
	}
	return s, nil
}

func (r *Room) add(s *Subscriber, style string) {
	delete(r.away, s.player)
	r.subs[s] = true
	r.sendSnapshot(s, style)
}

// SetStyle 切換 s 的戰報風格，並送出換成新風格的 battle.snapshot。
func (r *Room) SetStyle(ctx context.Context, s *Subscriber, style string) error {
	return r.do(ctx, func() {
		if r.subs[s] {
			r.sendSnapshot(s, style)
		}
	})
}

// Leave 取消訂閱。held 回報角色是否因此 (或先前被移除時) 進入重連時限，之後可再 Join。
func (r *Room) Leave(ctx context.Context, s *Subscriber) (held bool, err error) {
	err = r.call(ctx, func() {
		if r.subs[s] {
			r.drop(s)
		}
		held = r.away[s.player] > 0
	})
	return held, err
}

// Continue 在整備點讓全隊進入下一關。呼叫端負責確認呼叫者是隊長。
// 停留未滿 rest_min_ticks 回傳 ErrTooSoon，不在整備點回傳 ErrNotResting。
func (r *Room) Continue(ctx context.Context) error { return r.proceed(ctx, false) }

// Advance 讓全隊連續推進（WLD-12）：逐關打到滿 advance_stages 關，或遇到提前停止的條件
// 才停在整備點。限制與 Continue 相同。
func (r *Room) Advance(ctx context.Context) error { return r.proceed(ctx, true) }

func (r *Room) proceed(ctx context.Context, advance bool) error {
	var err error
	if callErr := r.call(ctx, func() {
		switch {
		case r.phase != PhaseRest:
			err = ErrNotResting
		case r.restFor < r.content.Rules.RestMinTicks:
			err = ErrTooSoon
		default:
			next, ok := r.content.Rules.Tower.Next(r.floor)
			if !ok {
				err = ErrTopFloor
				return
			}
			previous, from := r.floor, len(r.events)
			r.floor = next
			if err = r.newStage(); err != nil {
				r.floor = previous
				return
			}
			if advance {
				r.push = r.newPush()
			}
			clear(r.summary)
			clear(r.opened)
			r.phase = PhaseFight
			r.publish(from, true)
			if r.limit > 0 {
				r.fastForward(ctx)
			}
		}
	}); callErr != nil {
		return callErr
	}
	return err
}

// Return 在整備點讓全隊回城，帶回本趟全部收穫，不受停留時間限制。
// 呼叫端負責確認呼叫者是隊長。
func (r *Room) Return(ctx context.Context) error {
	var err error
	if callErr := r.call(ctx, func() {
		if r.phase != PhaseRest {
			err = ErrNotResting
			return
		}
		r.leave(ctx, false)
		r.publish(len(r.events), true)
	}); callErr != nil {
		return callErr
	}
	return err
}

// SetMode 在整備點改變角色的戰鬥模式，下一關起生效。改完之後至少要有一人使用自動戰鬥。
func (r *Room) SetMode(ctx context.Context, player string, mode combat.Mode) error {
	var err error
	if callErr := r.call(ctx, func() {
		switch {
		case mode != combat.ModeAttack && mode != combat.ModeDefend:
			err = ErrBadMode
		case !slices.Contains(r.players, player):
			err = ErrNoPlayer
		case r.phase != PhaseRest:
			err = ErrNotResting
		default:
			previous := r.chosen[player]
			r.chosen[player] = mode
			if !slices.ContainsFunc(r.players, func(id string) bool { return r.chosen[id] == combat.ModeAttack }) {
				r.chosen[player] = previous
				err = ErrNoAttacker
				return
			}
			r.modes[player] = mode
			r.publish(len(r.events), false)
		}
	}); callErr != nil {
		return callErr
	}
	return err
}

// call 讓房間 goroutine 執行 command 並等它完成。
func (r *Room) call(ctx context.Context, command func()) error {
	finished := make(chan struct{})
	if err := r.do(ctx, func() {
		defer close(finished)
		command()
	}); err != nil {
		return err
	}
	<-finished
	return nil
}

// do 把 command 交給房間 goroutine 執行；回傳 nil 代表房間已收下。
func (r *Room) do(ctx context.Context, command func()) error {
	select {
	case r.commands <- command:
		return nil
	case <-r.done:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Retreat 在關卡進行中讓全隊撤退（見 retreat），角色可立即再出戰。呼叫端負責確認呼叫者是隊長。
// 不在關卡進行中回傳 ErrNotFighting；整備點請用 Return。
func (r *Room) Retreat(ctx context.Context) error {
	var err error
	if callErr := r.call(ctx, func() {
		if r.phase != PhaseFight {
			err = ErrNotFighting
			return
		}
		from := len(r.events)
		r.retreat(ctx, RetreatOrder)
		r.publish(from, true)
	}); callErr != nil {
		return callErr
	}
	return err
}
