package gateway

import (
	"context"
	"errors"
	"log/slog"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/party"
)

// Friends 查詢好友關係。
type Friends interface {
	// Friend 回傳名稱是 name 的好友的帳號；不是好友時回傳 account.ErrNotFriends。
	Friend(ctx context.Context, accountID int64, name string) (int64, error)
}

// Presence 回傳帳號目前的線上狀態（PTY-17）。
func (g *Gateway) Presence(accountID int64) account.Presence {
	g.mu.Lock()
	online := g.online[accountID] != nil
	g.mu.Unlock()
	switch {
	case !online:
		return account.PresenceOffline
	case g.InRun(accountID):
		return account.PresenceRun
	case g.parties.InParty(accountID):
		return account.PresenceParty
	default:
		return account.PresenceTown
	}
}

// FriendsChanged 通知帳號目前的連線重新讀取好友清單。
func (g *Gateway) FriendsChanged(accountID int64) {
	g.parties.FriendsChanged(accountID)
}

// inviteFriend 邀請好友加入自己的隊伍（PTY-18）；沒有隊伍時先建立一支（PTY-19）。
func (s *session) inviteFriend(ctx context.Context, req request) error {
	friends := s.gateway.opts.Friends
	if friends == nil {
		return s.fail(ctx, req.Seq, codeUnknownType, "未知的訊息種類")
	}
	var data friendInvite
	if err := decodeStrict(req.Data, &data); err != nil || data.Name == "" {
		return s.fail(ctx, req.Seq, codeInvalidData, "friend.invite 需要 name")
	}
	target, err := friends.Friend(ctx, s.accountID, data.Name)
	switch {
	case errors.Is(err, account.ErrNotFriends):
		return s.fail(ctx, req.Seq, codeNotFriends, account.ErrNotFriends.Error())
	case errors.Is(err, account.ErrNoCharacter):
		return s.fail(ctx, req.Seq, codeNoCharacter, account.ErrNoCharacter.Error())
	case err != nil:
		slog.Error("讀取好友失敗", "account", s.accountID, "error", err)
		return s.fail(ctx, req.Seq, codeInternal, "無法邀請好友")
	}
	joined := s.gateway.parties.Joined(s.party)
	if !joined && (s.fighting() || s.gateway.InRun(s.accountID)) {
		return s.fail(ctx, req.Seq, codeBattleInProgress, "戰鬥進行中")
	}
	// 組隊系統看不到單人爬塔，爬塔中的好友在這裡擋掉。
	if s.gateway.Presence(target) == account.PresenceRun {
		return s.fail(ctx, req.Seq, codeFriendBusy, "好友組隊中或爬塔中")
	}
	if !joined {
		// 成功的回應跟在 party.state 之後，由 forwardParty 送出。
		return s.enterParty(ctx, req, func(p party.Profile) error {
			return s.gateway.parties.CreateAndInvite(s.party, p, target, data.Name)
		})
	}
	if err := s.gateway.parties.Invite(s.party, target); err != nil {
		return s.partyResult(ctx, req, err)
	}
	return s.write(ctx, response{Type: typeFriendInvited, Data: friendInvited{Name: data.Name}})
}
