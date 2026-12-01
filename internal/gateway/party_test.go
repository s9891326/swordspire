package gateway

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/party"
)

// partyState 讀下一則訊息，要求是 party.state。
func (c *client) partyState() party.State {
	c.t.Helper()
	m := c.receive()
	var s party.State
	if m.Type != typePartyState {
		c.t.Fatalf("收到 %s %s，want party.state", m.Type, m.Data)
	}
	if err := json.Unmarshal(m.Data, &s); err != nil {
		c.t.Fatal(err)
	}
	return s
}

func TestPartyFlow(t *testing.T) {
	_, url := serve(t, slowTicks)
	leader, member := dial(t, url), dial(t, url)

	leader.send(`{"type":"party.create","seq":1,"data":{"public":true}}`)
	created := leader.partyState().Party
	if created == nil || !created.Public || created.Floor != 1 || len(created.Members) != 1 ||
		created.Members[0].Name == "" || created.Members[0].Weapon == "" {
		t.Fatalf("建立後 = %+v", created)
	}

	member.send(`{"type":"party.list","seq":1,"data":{"floor":1}}`)
	m := member.receive()
	var list partyListData
	if err := json.Unmarshal(m.Data, &list); err != nil || m.Type != typePartyList {
		t.Fatalf("收到 %s %s（%v）", m.Type, m.Data, err)
	}
	if list.Floor != 1 || len(list.Parties) != 1 || list.Parties[0].Code != created.Code {
		t.Fatalf("列表 = %+v", list)
	}

	member.send(fmt.Sprintf(`{"type":"party.join","seq":2,"data":{"code":%q}}`, created.Code))
	joined := member.partyState().Party
	if len(joined.Members) != 2 || joined.You != "p2" {
		t.Fatalf("加入後 = %+v", joined)
	}
	leader.partyState()

	member.send(`{"type":"party.depart","seq":3,"data":{}}`)
	member.wantError(3, "not_leader")
	leader.send(`{"type":"party.depart","seq":2,"data":{}}`)
	leader.wantError(2, "not_ready")
	leader.send(`{"type":"party.floor","seq":3,"data":{"floor":6}}`)
	leader.wantError(3, "floor_locked")

	for i, c := range []*client{leader, member} {
		c.send(fmt.Sprintf(`{"type":"party.ready","seq":%d,"data":{"ready":true}}`, 10+i))
		leader.partyState()
		member.partyState()
	}
	leader.send(`{"type":"party.depart","seq":20,"data":{}}`)
	for _, c := range []*client{leader, member} {
		if got := c.partyState(); got.Reason != party.ReasonDeparted {
			t.Fatalf("出發 = %+v", got)
		}
	}

	leader.send(`{"type":"party.transfer","seq":21,"data":{"member_id":"p2"}}`)
	leader.partyState()
	member.partyState()
	member.send(`{"type":"party.kick","seq":20,"data":{"member_id":"p1"}}`)
	if got := leader.partyState(); got.Party != nil || got.Reason != party.ReasonKicked {
		t.Fatalf("被踢 = %+v", got)
	}
	member.partyState()
	leader.send(fmt.Sprintf(`{"type":"party.join","seq":22,"data":{"code":%q}}`, created.Code))
	leader.wantError(22, "party_kicked")

	member.send(`{"type":"party.leave","seq":21,"data":{}}`)
	if got := member.partyState(); got.Party != nil || got.Reason != party.ReasonLeft {
		t.Fatalf("離開 = %+v", got)
	}
}

func TestPartyLeaderDisconnect(t *testing.T) {
	_, url := serve(t, slowTicks)
	token := newToken()
	leader, member := dialAs(t, url, token), dial(t, url)

	leader.send(`{"type":"party.create","seq":1,"data":{}}`)
	code := leader.partyState().Party.Code
	member.send(fmt.Sprintf(`{"type":"party.join","seq":1,"data":{"code":%q}}`, code))
	member.partyState()

	_ = leader.conn.CloseNow()
	got := member.partyState().Party
	if len(got.Members) != 1 || !got.Members[0].Leader || got.Members[0].ID != got.You {
		t.Fatalf("隊長離線後 = %+v", got)
	}

	// 同帳號的新連線取代舊連線時，舊連線離開隊伍。
	again := dialAs(t, url, token)
	again.send(fmt.Sprintf(`{"type":"party.join","seq":1,"data":{"code":%q}}`, code))
	again.partyState()
	member.partyState()
	newest := dialAs(t, url, token)
	again.wantClose(StatusReplaced)
	if got := member.partyState().Party; len(got.Members) != 1 {
		t.Fatalf("取代後 = %+v", got)
	}
	newest.send(`{"type":"party.leave","seq":1,"data":{}}`)
	newest.wantError(1, "not_in_party")
}

func TestPartyInvalid(t *testing.T) {
	_, url := serve(t, slowTicks)
	c := dial(t, url)

	tests := []struct {
		kind, data, code string
	}{
		{typePartyCreate, `{"name":"x"}`, codeInvalidData},
		{typePartyJoin, `{}`, codeInvalidData},
		{typePartyJoin, `{"code":"ZZZZZZ"}`, "party_not_found"},
		{typePartyList, `{"floor":-1}`, codeInvalidData},
		{typePartyReady, `{}`, codeInvalidData},
		{typePartyReady, `{"ready":true}`, "not_in_party"},
		{typePartyKick, `{}`, codeInvalidData},
		{typePartyTransfer, `{"member_id":""}`, codeInvalidData},
		{typePartyFloor, `{"floor":0}`, codeInvalidData},
		{typePartyDepart, `{"floor":1}`, codeInvalidData},
		{typePartyLeave, `null`, codeInvalidData},
		{"party.unknown", `{}`, codeUnknownType},
	}
	for i, tt := range tests {
		seq := int64(i + 1)
		c.send(fmt.Sprintf(`{"type":%q,"seq":%d,"data":%s}`, tt.kind, seq, tt.data))
		c.wantError(seq, tt.code)
	}
}

func TestPartyNeedsCharacter(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	characters := newFakeCharacters(c)
	characters.getErr = account.ErrNoCharacter
	_, url := serveWith(t, c, characters, slowTicks)
	player := dial(t, url)

	player.send(`{"type":"party.create","seq":1,"data":{}}`)
	player.wantError(1, codeNoCharacter)
}
