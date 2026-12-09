package gateway

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/s9891326/swordspire/internal/battle"
)

// runCodes 是整備點操作被房間拒絕時對應的錯誤碼。
var runCodes = []struct {
	err  error
	code string
}{
	{battle.ErrNotResting, codeNotResting},
	{battle.ErrNotFighting, codeNotFighting},
	{battle.ErrTooSoon, codeTooSoon},
	{battle.ErrTopFloor, codeTopFloor},
	{battle.ErrNoAttacker, codeNoAttacker},
	{battle.ErrBadMode, codeInvalidData},
	{battle.ErrFullHP, codeFullHP},
	{battle.ErrNoPotion, codeNoPotion},
	{battle.ErrPotionChanged, codePotionChanged},
	{battle.ErrNoEquip, codeInvalidData},
	{battle.ErrNoPlayer, codeNoBattle},
	{battle.ErrClosed, codeNoBattle},
}

// setRefill 記住帳號的自動補給門檻供之後出發使用，爬塔中時同時套用到房間。
func (s *session) setRefill(ctx context.Context, req request) error {
	var data runRefill
	if decodeStrict(req.Data, &data) != nil || data.Percent == nil ||
		(*data.Percent != 0 && !slices.Contains(s.gateway.content.Rules.RefillPercents, *data.Percent)) {
		return s.fail(ctx, req.Seq, codeInvalidData, "run.refill 需要可選的 percent")
	}
	s.gateway.mu.Lock()
	s.gateway.refills[s.accountID] = *data.Percent
	s.gateway.mu.Unlock()
	if w := s.current(); w != nil {
		// 門檻已驗證；房間已關閉時只需要記住偏好。
		if err := w.room.SetRefill(ctx, w.sub.Player(), *data.Percent); err != nil && !errors.Is(err, battle.ErrClosed) {
			return fmt.Errorf("設定自動補給: %w", err)
		}
	}
	return nil
}

// refill 回傳帳號最近一次設定的自動補給門檻，沒有設定時是 0（關閉）。
func (g *Gateway) refill(accountID int64) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.refills[accountID]
}

// handleRun 執行整備點的 run.mode、run.potion、run.continue、run.advance、run.return，以及戰鬥中的 run.retreat。
// 改模式與喝藥是每位角色自己的事；繼續與回城由隊長決定，單人出戰時就是本人。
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
	case typeRunEquip:
		var data runEquip
		if decodeStrict(req.Data, &data) != nil || data.EquipmentID < 1 || (data.Slot != "main_hand" && data.Slot != "off_hand") {
			return s.fail(ctx, req.Seq, codeInvalidData, "run.equip 需要 equipment_id 與 slot（main_hand 或 off_hand）")
		}
		err = w.room.Equip(ctx, w.sub.Player(), data.EquipmentID, data.Slot)
		var rejected *battle.EquipError
		if errors.As(err, &rejected) {
			return s.fail(ctx, req.Seq, codeEquipRejected, rejected.Message)
		}
	case typeRunPotion:
		var data runPotion
		if decodeStrict(req.Data, &data) != nil || data.Have < 1 {
			return s.fail(ctx, req.Seq, codeInvalidData, "run.potion 需要正整數 have")
		}
		err = w.room.Drink(ctx, w.sub.Player(), data.Have)
	default:
		if decodeStrict(req.Data, &struct{}{}) != nil {
			return s.fail(ctx, req.Seq, codeInvalidData, req.Type+" 的 data 需為空物件")
		}
		parties := s.gateway.parties
		if parties.Joined(s.party) && !parties.IsLeader(s.party) {
			return s.fail(ctx, req.Seq, codeNotLeader, "只有隊長能決定繼續、回城或撤退")
		}
		switch req.Type {
		case typeRunContinue:
			err = w.room.Continue(ctx)
		case typeRunAdvance:
			err = w.room.Advance(ctx)
		case typeRunRetreat:
			err = w.room.Retreat(ctx)
		default:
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
