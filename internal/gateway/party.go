package gateway

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/party"
)

// refreshTimeout 是回城時重讀全隊角色資料的時限。
const refreshTimeout = 5 * time.Second

// 組隊錯誤對應的錯誤碼。
var partyCodes = []struct {
	err  error
	code string
}{
	{party.ErrInParty, codeInParty},
	{party.ErrNotInParty, "not_in_party"},
	{party.ErrNotFound, "party_not_found"},
	{party.ErrFull, "party_full"},
	{party.ErrKicked, "party_kicked"},
	{party.ErrNotLeader, codeNotLeader},
	{party.ErrBadInfo, codeInvalidData},
	{party.ErrMemberOffline, "member_offline"},
	{party.ErrFloorLocked, "floor_locked"},
	{party.ErrEventClosed, codeEventClosed},
	{party.ErrNoMember, "no_member"},
	{party.ErrInBattle, codeBattleInProgress},
	{party.ErrNoAttacker, codeNoAttacker},
	{party.ErrBadMode, codeInvalidData},
	{party.ErrBadChat, codeInvalidData},
	{party.ErrOffline, "friend_offline"},
	{party.ErrBusy, codeFriendBusy},
	{party.ErrTargetKicked, "party_kicked"},
}

// handleParty 執行一則 party.* 或 chat.send 訊息；回傳錯誤代表連線應中斷。
func (s *session) handleParty(ctx context.Context, req request) error {
	parties := s.gateway.parties
	switch req.Type {
	case typePartyCreate:
		var data partyCreate
		if err := decodeStrict(req.Data, &data); err != nil {
			return s.fail(ctx, req.Seq, codeInvalidData, "party.create 只接受 public、name、description")
		}
		if s.fighting() {
			return s.fail(ctx, req.Seq, codeBattleInProgress, "戰鬥進行中")
		}
		return s.enterParty(ctx, req, func(p party.Profile) error {
			return parties.CreateWithInfo(s.party, p, data.Public, party.Info{Name: data.Name, Description: data.Description})
		})
	case typePartyJoin:
		var data partyJoin
		if err := decodeStrict(req.Data, &data); err != nil || data.Code == "" {
			return s.fail(ctx, req.Seq, codeInvalidData, "party.join 需要 code")
		}
		// 已在隊伍中由 Join 回報：斷線後接回的隊員依此確認位置還在。
		if s.fighting() && !parties.Joined(s.party) {
			return s.fail(ctx, req.Seq, codeBattleInProgress, "戰鬥進行中")
		}
		return s.enterParty(ctx, req, func(p party.Profile) error {
			return parties.Join(s.party, p, data.Code)
		})
	case typePartyList:
		var data partyList
		if err := decodeStrict(req.Data, &data); err != nil || data.Floor < 0 {
			return s.fail(ctx, req.Seq, codeInvalidData, "party.list 只接受非負的 floor")
		}
		return s.write(ctx, response{Type: typePartyList, Data: partyListData{
			Floor: data.Floor, Parties: parties.List(data.Floor),
		}})
	case typePartyMode:
		var data partyMode
		if err := decodeStrict(req.Data, &data); err != nil {
			return s.fail(ctx, req.Seq, codeInvalidData, "party.mode 需要 mode")
		}
		return s.partyResult(ctx, req, parties.SetMode(s.party, data.Mode))
	case typePartyKick, typePartyTransfer:
		var data partyTarget
		if err := decodeStrict(req.Data, &data); err != nil || data.MemberID == "" {
			return s.fail(ctx, req.Seq, codeInvalidData, req.Type+" 需要 member_id")
		}
		op := parties.Kick
		if req.Type == typePartyTransfer {
			op = parties.Transfer
		}
		return s.partyResult(ctx, req, op(s.party, data.MemberID))
	case typePartyFloor:
		var data partyFloor
		if err := decodeStrict(req.Data, &data); err != nil || (data.Floor < 1 && data.Floor != content.EventFloor) {
			return s.fail(ctx, req.Seq, codeInvalidData, "party.floor 需要正整數或活動挑戰的 floor")
		}
		return s.partyResult(ctx, req, parties.SetFloor(s.party, data.Floor))
	case typePartyLeave, typePartyDepart:
		if err := decodeStrict(req.Data, &struct{}{}); err != nil {
			return s.fail(ctx, req.Seq, codeInvalidData, req.Type+" 的 data 需為空物件")
		}
		if req.Type == typePartyDepart {
			return s.depart(ctx, req)
		}
		return s.partyResult(ctx, req, parties.Leave(s.party))
	case typeChatSend:
		var data chatSend
		if err := decodeStrict(req.Data, &data); err != nil {
			return s.fail(ctx, req.Seq, codeInvalidData, "chat.send 只接受 text")
		}
		return s.partyResult(ctx, req, parties.Say(s.party, data.Text))
	default:
		return s.fail(ctx, req.Seq, codeUnknownType, "未知的訊息種類")
	}
}

// enterParty 以目前的角色資料建立或加入隊伍。
func (s *session) enterParty(ctx context.Context, req request, enter func(party.Profile) error) error {
	sheet, err := s.gateway.characters.Get(ctx, s.accountID)
	if errors.Is(err, account.ErrNoCharacter) {
		return s.fail(ctx, req.Seq, codeNoCharacter, account.ErrNoCharacter.Error())
	}
	if err != nil {
		slog.Error("讀取角色失敗", "account", s.accountID, "error", err)
		return s.fail(ctx, req.Seq, codeInternal, "無法加入隊伍")
	}
	return s.partyResult(ctx, req, enter(s.gateway.profile(sheet)))
}

// profile 是角色在隊伍中顯示與判斷起始關用的資料。
func (g *Gateway) profile(sheet account.Sheet) party.Profile {
	return party.Profile{
		Name: sheet.Name, Level: sheet.Level, Weapon: g.content.Weapons[sheet.WeaponID].Name,
		Floors: g.startFloors(sheet.UnlockedStages),
	}
}

// refreshProfiles 在戰鬥結束、結算完成後重讀隊員角色，更新隊伍中的等級、武器與起始關。
func (g *Gateway) refreshProfiles(accounts []int64) {
	ctx, cancel := context.WithTimeout(context.Background(), refreshTimeout)
	defer cancel()
	for _, id := range accounts {
		sheet, err := g.characters.Get(ctx, id)
		if err != nil {
			slog.Error("回城更新隊員資料失敗", "account", id, "error", err)
			continue
		}
		g.parties.Refresh(id, g.profile(sheet))
	}
}

// depart 由隊長出發：全隊進入同一個戰鬥房間。
func (s *session) depart(ctx context.Context, req request) error {
	departure, err := s.gateway.parties.Depart(s.party)
	if err != nil {
		return s.partyResult(ctx, req, err)
	}
	heroes := make([]battle.Hero, len(departure.Members))
	for i, m := range departure.Members {
		sheet, err := s.gateway.characters.Get(ctx, m.AccountID)
		if err != nil {
			departure.Abort()
			slog.Error("讀取隊員角色失敗", "account", m.AccountID, "error", err)
			return s.fail(ctx, req.Seq, codeInternal, "無法開始戰鬥")
		}
		heroes[i] = s.gateway.hero(m.AccountID, sheet)
		heroes[i].Mode = m.Mode
	}
	accounts := make([]int64, len(departure.Members))
	for i, m := range departure.Members {
		accounts[i] = m.AccountID
	}
	room, seeds, err := s.gateway.newRoom(heroes, accounts, departure.Floor)
	if err != nil {
		departure.Abort()
		slog.Error("建立戰鬥失敗", "error", err)
		return s.fail(ctx, req.Seq, codeInternal, "無法開始戰鬥")
	}
	// 離線的成員不訂閱房間，角色仍參戰並結算。
	for i, member := range s.gateway.startTrip(room, accounts) {
		if member != nil {
			member.watch(room, battle.PlayerID(i), "")
		}
	}
	slog.Info("隊伍出發", "heroes", loggable(heroes), "seed1", seeds[0], "seed2", seeds[1])
	s.gateway.run(room, func() {
		s.gateway.refreshProfiles(accounts)
		departure.Finish()
	})
	return nil
}

// partyResult 把被拒絕的操作回報給客戶端；成功的結果由 party.state 送出。
func (s *session) partyResult(ctx context.Context, req request, err error) error {
	if err == nil {
		return nil
	}
	for _, c := range partyCodes {
		if errors.Is(err, c.err) {
			return s.fail(ctx, req.Seq, c.code, c.err.Error())
		}
	}
	// 只剩連線已失效：連線正在中斷中。
	slog.Debug("組隊操作失敗", "account", s.accountID, "type", req.Type, "error", err)
	return s.fail(ctx, req.Seq, codeInternal, "無法執行組隊操作")
}

// forwardParty 把隊伍狀態、聊天訊息與好友通知寫給客戶端。寫入失敗或跟不上進度時中斷連線。
func (s *session) forwardParty(ctx context.Context) {
	for state := range s.party.States() {
		message := response{Type: typePartyState, Data: state}
		switch {
		case state.Chat != nil:
			message = response{Type: typeChatMessages, Data: state.Chat}
		case state.Invited != "":
			message = response{Type: typeFriendInvited, Data: friendInvited{Name: state.Invited, Created: true}}
		case state.Invitation != nil:
			message = response{Type: typeFriendInvitation, Data: state.Invitation}
		case state.FriendsChanged:
			message = response{Type: typeFriendChanged, Data: struct{}{}}
		}
		if err := s.write(ctx, message); err != nil {
			slog.Debug("寫入失敗", "error", err)
			_ = s.conn.CloseNow()
			return
		}
	}
	// 中斷連線時 ctx 先取消；否則是 channel 因跟不上進度而關閉。
	if ctx.Err() == nil {
		_ = s.conn.Close(StatusPolicyViolation, "接收速度過慢")
	}
}

// startFloors 回傳已解鎖的起始關（全塔序號），不含不需解鎖的第 1 關。
func (g *Gateway) startFloors(unlocked []int) []int {
	return g.content.Rules.Tower.StartStages(unlocked)[1:]
}
