package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/party"
)

// fakeFriends 是名稱 → 好友帳號，對任何詢問者都相同。
type fakeFriends map[string]int64

func (f fakeFriends) Friend(_ context.Context, _ int64, name string) (int64, error) {
	if id, ok := f[name]; ok {
		return id, nil
	}
	return 0, account.ErrNotFriends
}

// wantType 讀下一則訊息，要求種類是 typ，並解析到 v。
func (c *client) wantType(typ string, v any) {
	c.t.Helper()
	m := c.receive()
	if m.Type != typ {
		c.t.Fatalf("收到 %s %s，want %s", m.Type, m.Data, typ)
	}
	if err := json.Unmarshal(m.Data, v); err != nil {
		c.t.Fatal(err)
	}
}

func TestFriendInvite(t *testing.T) {
	friendToken := newToken()
	friendID, _, _ := strings.Cut(friendToken, ":")
	var id int64
	if _, err := fmt.Sscan(friendID, &id); err != nil {
		t.Fatal(err)
	}
	opts := slowTicks
	opts.Friends = fakeFriends{"好友": id, "離線": 1 << 40}
	g, url := serve(t, opts)
	if got := g.Presence(id); got != account.PresenceOffline {
		t.Errorf("連線前 = %s", got)
	}
	leader, friend := dial(t, url), dialAs(t, url, friendToken)
	// 握手完成時伺服器可能還沒登記好友的連線，等登記後再邀請。
	for deadline := time.Now().Add(5 * time.Second); g.Presence(id) == account.PresenceOffline; {
		if time.Now().After(deadline) {
			t.Fatal("好友連線後仍為離線")
		}
		time.Sleep(time.Millisecond)
	}

	leader.send(`{"type":"party.create","seq":2,"data":{}}`)
	code := leader.partyState().Party.Code
	leader.send(`{"type":"friend.invite","seq":3,"data":{"name":"路人"}}`)
	leader.wantError(3, codeNotFriends)
	leader.send(`{"type":"friend.invite","seq":4,"data":{"name":"離線"}}`)
	leader.wantError(4, "friend_offline")
	leader.send(`{"type":"friend.invite","seq":5,"data":{}}`)
	leader.wantError(5, codeInvalidData)

	leader.send(`{"type":"friend.invite","seq":6,"data":{"name":"好友"}}`)
	var ack friendInvite
	leader.wantType(typeFriendInvited, &ack)
	var invitation party.Invitation
	friend.wantType(typeFriendInvitation, &invitation)
	if ack.Name != "好友" || invitation.Code != code || invitation.Name == "" || invitation.Floor != 1 {
		t.Fatalf("回應 = %+v，邀請 = %+v", ack, invitation)
	}
	if got := g.Presence(id); got != account.PresenceTown {
		t.Errorf("在城鎮 = %s", got)
	}

	g.FriendsChanged(id)
	friend.wantType(typeFriendChanged, &struct{}{})

	friend.send(fmt.Sprintf(`{"type":"party.join","seq":1,"data":{"code":%q}}`, code))
	friend.partyState()
	leader.partyState()
	if got := g.Presence(id); got != account.PresenceParty {
		t.Errorf("組隊中 = %s", got)
	}
	leader.send(`{"type":"friend.invite","seq":7,"data":{"name":"好友"}}`)
	leader.wantError(7, codeFriendBusy)

	friend.send(`{"type":"party.leave","seq":2,"data":{}}`)
	friend.partyState()
	leader.partyState()
	friend.send(`{"type":"battle.start","seq":3,"data":{}}`)
	friend.snapshot()
	if got := g.Presence(id); got != account.PresenceRun {
		t.Errorf("爬塔中 = %s", got)
	}
	leader.send(`{"type":"friend.invite","seq":8,"data":{"name":"好友"}}`)
	leader.wantError(8, codeFriendBusy)
}

func TestFriendInviteWithoutParty(t *testing.T) {
	friendToken := newToken()
	friendID, _, _ := strings.Cut(friendToken, ":")
	var id int64
	if _, err := fmt.Sscan(friendID, &id); err != nil {
		t.Fatal(err)
	}
	opts := slowTicks
	opts.Friends = fakeFriends{"好友": id, "離線": 1 << 40}
	g, url := serve(t, opts)
	inviterToken := newToken()
	inviterID, _, _ := strings.Cut(inviterToken, ":")
	var self int64
	if _, err := fmt.Sscan(inviterID, &self); err != nil {
		t.Fatal(err)
	}
	inviter, friend := dialAs(t, url, inviterToken), dialAs(t, url, friendToken)

	// 條件不符時不建立隊伍。
	inviter.send(`{"type":"friend.invite","seq":1,"data":{"name":"路人"}}`)
	inviter.wantError(1, codeNotFriends)
	inviter.send(`{"type":"friend.invite","seq":2,"data":{"name":"離線"}}`)
	inviter.wantError(2, "friend_offline")
	friend.send(`{"type":"party.create","seq":1,"data":{}}`)
	friend.partyState()
	inviter.send(`{"type":"friend.invite","seq":3,"data":{"name":"好友"}}`)
	inviter.wantError(3, codeFriendBusy)
	friend.send(`{"type":"party.leave","seq":2,"data":{}}`)
	friend.partyState()

	inviter.send(`{"type":"friend.invite","seq":4,"data":{"name":"好友"}}`)
	created := inviter.partyState().Party
	if created == nil || created.Public || len(created.Members) != 1 || !created.Members[0].Leader {
		t.Fatalf("隊伍 = %+v", created)
	}
	var ack friendInvited
	inviter.wantType(typeFriendInvited, &ack)
	var invitation party.Invitation
	friend.wantType(typeFriendInvitation, &invitation)
	if ack != (friendInvited{Name: "好友", Created: true}) || invitation.Code != created.Code {
		t.Fatalf("回應 = %+v，邀請 = %+v", ack, invitation)
	}
	friend.send(fmt.Sprintf(`{"type":"party.join","seq":3,"data":{"code":%q}}`, invitation.Code))
	if got := friend.partyState().Party; got == nil || len(got.Members) != 2 {
		t.Fatalf("加入後 = %+v", got)
	}
	inviter.partyState()

	// 單人爬塔中不能邀請。
	friend.send(`{"type":"party.leave","seq":4,"data":{}}`)
	friend.partyState()
	inviter.partyState()
	inviter.send(`{"type":"party.leave","seq":5,"data":{}}`)
	inviter.partyState()
	inviter.send(`{"type":"battle.start","seq":6,"data":{}}`)
	inviter.snapshot()
	inviter.send(`{"type":"friend.invite","seq":7,"data":{"name":"好友"}}`)
	inviter.wantError(7, codeBattleInProgress)
	if g.parties.InParty(self) {
		t.Error("爬塔中不應建立隊伍")
	}
}

func TestFriendInviteDisabled(t *testing.T) {
	_, url := serve(t, slowTicks)
	c := dial(t, url)
	c.send(`{"type":"friend.invite","seq":1,"data":{"name":"好友"}}`)
	c.wantError(1, codeUnknownType)
}
