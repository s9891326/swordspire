package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/battle"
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
	leader.send(`{"type":"party.floor","seq":3,"data":{"floor":6}}`)
	leader.wantError(3, "floor_locked")

	leader.send(`{"type":"party.depart","seq":20,"data":{}}`)
	// 隊伍狀態與戰鬥快照由不同 goroutine 送出，先後不固定。
	for i, c := range []*client{leader, member} {
		departed, snap := c.departure()
		if departed.Reason != party.ReasonDeparted || !departed.Party.InBattle {
			t.Fatalf("出發 = %+v", departed)
		}
		if snap.You != battle.PlayerID(i) || len(snap.Fighters) != 3 {
			t.Fatalf("快照 = %+v", snap)
		}
	}

	leader.send(`{"type":"party.transfer","seq":21,"data":{"member_id":"p2"}}`)
	leader.partyState()
	member.partyState()
	member.send(`{"type":"party.kick","seq":20,"data":{"member_id":"p1"}}`)
	member.wantError(20, codeBattleInProgress)
	leader.send(`{"type":"battle.start","seq":22,"data":{}}`)
	leader.wantError(22, codeBattleInProgress)
	// 戰鬥中離開隊伍後，原本的戰鬥結束前不能另組隊伍。
	leader.send(`{"type":"party.leave","seq":23,"data":{}}`)
	if got := leader.partyState(); got.Party != nil || got.Reason != party.ReasonLeft {
		t.Fatalf("隊員離開 = %+v", got)
	}
	member.partyState()
	leader.send(`{"type":"party.create","seq":24,"data":{}}`)
	leader.wantError(24, codeBattleInProgress)
	leader.send(fmt.Sprintf(`{"type":"party.join","seq":25,"data":{"code":%q}}`, created.Code))
	leader.wantError(25, codeBattleInProgress)

	member.send(`{"type":"party.leave","seq":21,"data":{}}`)
	if got := member.partyState(); got.Party != nil || got.Reason != party.ReasonLeft {
		t.Fatalf("離開 = %+v", got)
	}
}

// departure 讀取出發時收到的隊伍狀態與戰鬥快照。兩者分開傳送，先後不一定；
// 快照之後的戰鬥訊息可能比隊伍狀態早到，留給之後讀取。
func (c *client) departure() (party.State, battle.Snapshot) {
	c.t.Helper()
	var state party.State
	var snap battle.Snapshot
	var early []message
	for gotState, gotSnap := false, false; !gotState || !gotSnap; {
		m := c.next()
		var err error
		switch {
		case m.Type == typePartyState && !gotState:
			gotState = true
			err = json.Unmarshal(m.Data, &state)
		case m.Type == battle.TypeSnapshot && !gotSnap:
			gotSnap = true
			err = json.Unmarshal(m.Data, &snap)
		case gotSnap && strings.HasPrefix(m.Type, "battle."), gotSnap && m.Type == battle.TypeIntermission:
			early = append(early, m)
		default:
			c.t.Fatalf("收到 %s %s", m.Type, m.Data)
		}
		if err != nil {
			c.t.Fatal(err)
		}
	}
	c.held = append(early, c.held...)
	return state, snap
}

// formParty 建立一支隊伍並讓所有人準備好，第一位是隊長。
func formParty(t *testing.T, clients ...*client) {
	t.Helper()
	for _, c := range clients[1:] {
		c.autoReturn = false
	}
	clients[0].send(`{"type":"party.create","seq":1,"data":{}}`)
	code := clients[0].partyState().Party.Code
	for i, c := range clients[1:] {
		c.send(fmt.Sprintf(`{"type":"party.join","seq":1,"data":{"code":%q}}`, code))
		for _, joined := range clients[:i+2] {
			joined.partyState()
		}
	}
}

// partyBattle 讀到戰鬥結束且隊伍回到城鎮，回傳各批更新。
func (c *client) partyBattle() (updates []battle.Update, returned party.State) {
	c.t.Helper()
	ended := false
	for !ended || returned.Reason == "" {
		m := c.receive()
		switch m.Type {
		case battle.TypeEvents:
			var u battle.Update
			if err := json.Unmarshal(m.Data, &u); err != nil {
				c.t.Fatal(err)
			}
			updates = append(updates, u)
			ended = u.Ended
		case typePartyState:
			if err := json.Unmarshal(m.Data, &returned); err != nil {
				c.t.Fatal(err)
			}
		default:
			c.t.Fatalf("收到 %s %s", m.Type, m.Data)
		}
	}
	return updates, returned
}

func TestPartyBattle(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	characters := newFakeCharacters(c)
	_, url := serveWith(t, c, characters, fast)
	players := []*client{dial(t, url), dial(t, url), dial(t, url)}
	formParty(t, players...)
	players[2].send(`{"type":"party.mode","seq":3,"data":{"mode":"defend"}}`)
	for _, p := range players {
		p.partyState()
	}
	players[0].send(`{"type":"battle.start","seq":3,"data":{}}`)
	players[0].wantError(3, codeInParty)

	for round := range 2 {
		players[0].send(`{"type":"party.depart","seq":20,"data":{}}`)
		for i, p := range players {
			_, snap := p.departure()
			if snap.Style != content.StyleMixed || snap.You != battle.PlayerID(i) || snap.Fighters[2].Mode != "defend" {
				t.Fatalf("成員 %d 快照 = %+v", i, snap)
			}
		}
		var first []battle.Update
		for i, p := range players {
			updates, returned := p.partyBattle()
			if returned.Reason != party.ReasonReturned || returned.Party.InBattle {
				t.Fatalf("回城 = %+v", returned)
			}
			end := updates[len(updates)-1]
			if end.Settlement == nil || !end.Settlement.Saved {
				t.Fatalf("成員 %d 結算 = %+v", i, end.Settlement)
			}
			if i == 0 {
				first = updates
				continue
			}
			// 風格只改變文字：所有成員依相同順序看到相同的狀態與事件。
			if len(updates) != len(first) {
				t.Fatalf("成員 %d 收到 %d 批，隊長 %d 批", i, len(updates), len(first))
			}
			for j, u := range updates {
				want := first[j]
				if u.Tick != want.Tick || !reflect.DeepEqual(u.Fighters, want.Fighters) || !slices.EqualFunc(u.Lines, want.Lines,
					func(a, b battle.Line) bool { return a.Seq == b.Seq && a.Tick == b.Tick && a.Category == b.Category }) {
					t.Fatalf("成員 %d 第 %d 批 = %+v，want %+v", i, j, u, want)
				}
			}
		}
		if got := len(characters.settled()); got != 6*(round+1) {
			t.Fatalf("結算 %d 次", got)
		}
	}
}

// 隊員在戰鬥中斷線，角色仍參戰並結算。
func TestPartyMemberDisconnectsInBattle(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	characters := newFakeCharacters(c)
	_, url := serveWith(t, c, characters, Options{TickInterval: 5 * time.Millisecond, Rate: 1000, Burst: 1000, Live: true})
	leader, member := dial(t, url), dial(t, url)
	formParty(t, leader, member)
	leader.send(`{"type":"party.depart","seq":3,"data":{}}`)
	leader.departure()
	member.departure()
	_ = member.conn.CloseNow()

	for ended, returned := false, false; !ended || !returned; {
		m := leader.receive()
		switch m.Type {
		case battle.TypeEvents:
			var u battle.Update
			if err := json.Unmarshal(m.Data, &u); err != nil {
				t.Fatal(err)
			}
			ended = u.Ended
		case typePartyState:
			var s party.State
			if err := json.Unmarshal(m.Data, &s); err != nil {
				t.Fatal(err)
			}
			returned = s.Reason == party.ReasonReturned
		}
	}
	if got := len(characters.settled()); got != 4 {
		t.Errorf("結算 %d 次，want 4（每位角色過關與回城各一次）", got)
	}
}

func TestPartyDepartFails(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	characters := newFakeCharacters(c)
	_, url := serveWith(t, c, characters, slowTicks)
	leader := dial(t, url)
	formParty(t, leader)
	characters.setGetErr(errors.New("資料庫故障"))

	leader.send(`{"type":"party.depart","seq":3,"data":{}}`)
	// 錯誤與隊伍狀態由不同 goroutine 送出，先後不固定。
	var states []party.State
	failed := false
	for range 3 {
		m := leader.receive()
		if m.Type == typeError {
			failed = m.Seq == 3
			continue
		}
		var s party.State
		if err := json.Unmarshal(m.Data, &s); m.Type != typePartyState || err != nil {
			t.Fatalf("收到 %s %s（%v）", m.Type, m.Data, err)
		}
		states = append(states, s)
	}
	if !failed || len(states) != 2 || states[0].Reason != party.ReasonDeparted ||
		states[1].Reason != "" || states[1].Party.InBattle {
		t.Fatalf("錯誤 %v，狀態 %+v", failed, states)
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
		{typePartyCreate, `{"title":"x"}`, codeInvalidData},
		{typePartyCreate, `{"name":"超過二十個字的隊伍名稱超過二十個字的隊伍名稱"}`, codeInvalidData},
		{typePartyJoin, `{}`, codeInvalidData},
		{typePartyJoin, `{"code":"ZZZZZZ"}`, "party_not_found"},
		{typePartyList, `{"floor":-1}`, codeInvalidData},
		{typePartyMode, `{}`, codeInvalidData},
		{typePartyMode, `{"mode":"attack"}`, "not_in_party"},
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

// 爬塔中的隊員再次加入時得到 in_party：斷線後接回的隊員依此確認位置還在。
func TestJoinDuringOwnRun(t *testing.T) {
	c := projectContent(t)
	_, url := serveWith(t, c, newFakeCharacters(c), slowTicks)
	leader, member := dial(t, url), dial(t, url)
	formParty(t, leader, member)
	leader.send(`{"type":"party.depart","seq":2,"data":{}}`)
	state, _ := member.departure()
	member.send(fmt.Sprintf(`{"type":"party.join","seq":3,"data":{"code":%q}}`, state.Party.Code))
	member.wantError(3, codeInParty)

	// 單人爬塔中仍然是戰鬥進行中。
	solo := dial(t, url)
	solo.send(`{"type":"battle.start","seq":1,"data":{}}`)
	solo.snapshot()
	solo.send(fmt.Sprintf(`{"type":"party.join","seq":2,"data":{"code":%q}}`, state.Party.Code))
	solo.wantError(2, codeBattleInProgress)
}
