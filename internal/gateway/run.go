package gateway

import (
	"context"
	"errors"
	"fmt"

	"github.com/s9891326/swordspire/internal/battle"
)

// runCodes 是整備點操作被房間拒絕時對應的錯誤碼。
var runCodes = []struct {
	err  error
	code string
}{
	{battle.ErrNotResting, codeNotResting},
	{battle.ErrTooSoon, codeTooSoon},
	{battle.ErrTopFloor, codeTopFloor},
	{battle.ErrNoAttacker, codeNoAttacker},
	{battle.ErrBadMode, codeInvalidData},
	{battle.ErrClosed, codeNoBattle},
}

// handleRun 執行整備點的 run.mode、run.continue、run.return。
// 改模式是每位角色自己的事；繼續與回城由隊長決定，單人出戰時就是本人。
func (s *session) handleRun(ctx context.Context, req request) error {
	w := s.current()
	if w == nil {
		return s.fail(ctx, req.Seq, codeNoBattle, "尚未開始戰鬥")
	}
	var err error
	switch req.Type {
	case typeRunMode:
		var data runMode
		if decodeStrict(req.Data, &data) != nil {
			return s.fail(ctx, req.Seq, codeInvalidData, "run.mode 只接受 mode")
		}
		if err = w.room.SetMode(ctx, w.sub.Player(), data.Mode); err == nil {
			// 回到城鎮後沿用這次的選擇；不在隊伍中時沒有記錄可更新。
			_ = s.gateway.parties.SetRunMode(s.party, data.Mode)
		}
	default:
		if decodeStrict(req.Data, &struct{}{}) != nil {
			return s.fail(ctx, req.Seq, codeInvalidData, req.Type+" 的 data 需為空物件")
		}
		parties := s.gateway.parties
		if parties.Joined(s.party) && !parties.IsLeader(s.party) {
			return s.fail(ctx, req.Seq, codeNotLeader, "只有隊長能決定繼續或回城")
		}
		if req.Type == typeRunContinue {
			err = w.room.Continue(ctx)
		} else {
			err = w.room.Return(ctx)
		}
	}
	if err == nil {
		return nil
	}
	for _, c := range runCodes {
		if errors.Is(err, c.err) {
			return s.fail(ctx, req.Seq, c.code, c.err.Error())
		}
	}
	if ctx.Err() != nil {
		return fmt.Errorf("整備點操作: %w", ctx.Err())
	}
	return s.fail(ctx, req.Seq, codeInternal, "無法執行整備點操作")
}
