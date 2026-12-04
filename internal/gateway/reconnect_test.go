package gateway

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/party"
)

// reconnectServer 的重連時限是 window 個 tick。
func reconnectServer(t *testing.T, window int, tick time.Duration) (*fakeCharacters, string) {
	t.Helper()
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	c.Rules.ReconnectTicks = window
	characters := newFakeCharacters(c)
	_, url := serveWith(t, c, characters, Options{TickInterval: tick, Rate: 1000, Burst: 1000, Live: true})
	return characters, url
}

// until 讀訊息直到 done 回傳 true。
func (c *client) until(done func(message) bool) {
	c.t.Helper()
	for !done(c.receive()) {
	}
}

// partyUntil 讀訊息直到出現符合條件的 party.state，略過戰鬥訊息。
func (c *client) partyUntil(ok func(party.State) bool) party.State {
	c.t.Helper()
	var s party.State
	c.until(func(m message) bool {
		if m.Type != typePartyState {
			return false
		}
		s = party.State{}
		if err := json.Unmarshal(m.Data, &s); err != nil {
			c.t.Fatal(err)
		}
		return ok(s)
	})
	return s
}

func TestReconnectToPartyBattle(t *testing.T) {
	// slowTicks 讓戰鬥停在出發狀態。
	_, url := serve(t, slowTicks)
	token := newToken()
	leader, member := dialAs(t, url, token), dial(t, url)
	formParty(t, leader, member)
	leader.send(`{"type":"party.depart","seq":3,"data":{}}`)
	leader.departure()
	member.departure()

	_ = leader.conn.CloseNow()
	offline := member.partyState().Party
	if len(offline.Members) != 2 || !offline.Members[0].Offline || !offline.Members[1].Leader {
		t.Fatalf("斷線後 = %+v", offline)
	}

	again := dialAs(t, url, token)
	state, snap := again.departure() // 重連同樣收到隊伍狀態與快照
	if state.Party == nil || state.Party.You != "p1" || !state.Party.InBattle || state.Party.Members[0].Offline {
		t.Fatalf("重連後隊伍 = %+v", state.Party)
	}
	if snap.You != battle.PlayerID(0) || snap.Ended || len(snap.Fighters) != 3 {
		t.Fatalf("重連後快照 = %+v", snap)
	}
	again.send(`{"type":"battle.start","seq":1,"data":{}}`)
	member.partyState()
	again.wantError(1, codeBattleInProgress)

	// 舊連線還沒中斷時，新連線同樣接手。
	newest := dialAs(t, url, token)
	state, snap = newest.departure()
	if state.Party == nil || state.Party.You != "p1" || snap.You != battle.PlayerID(0) {
		t.Fatalf("取代後 = %+v %+v", state.Party, snap)
	}
}

func TestReconnectReceivesEvents(t *testing.T) {
	characters, url := reconnectServer(t, 100000, 5*time.Millisecond)
	token := newToken()
	first := dialAs(t, url, token)
	first.send(`{"type":"battle.start","seq":1,"data":{}}`)
	first.snapshot()
	_ = first.conn.CloseNow()

	again := dialAs(t, url, token)
	if snap := again.snapshot(); !snap.Ended {
		again.untilEnd(len(snap.Lines))
	}
	if got := len(characters.settled()); got != 2 {
		t.Errorf("結算 %d 次，want 2（過關與回城各一次）", got)
	}
}

// 超過時限：隊伍位置移除，角色仍結算，新連線不再接回。
func TestReconnectExpired(t *testing.T) {
	characters, url := reconnectServer(t, 3, 5*time.Millisecond)
	token := newToken()
	leader, member := dial(t, url), dialAs(t, url, token)
	formParty(t, leader, member)
	leader.send(`{"type":"party.depart","seq":3,"data":{}}`)
	// 接上戰鬥後才斷線；在城鎮斷線會直接離開隊伍。隊伍狀態在連線接上房間之前就會廣播，
	// 所以要等到快照，兩者先後不固定。
	var inBattle, watching bool
	member.until(func(m message) bool {
		switch m.Type {
		case battle.TypeSnapshot:
			watching = true
		case typePartyState:
			var s party.State
			if err := json.Unmarshal(m.Data, &s); err != nil {
				t.Fatal(err)
			}
			inBattle = inBattle || s.Party != nil && s.Party.InBattle
		}
		return inBattle && watching
	})
	leader.partyUntil(func(s party.State) bool { return s.Party != nil && s.Party.InBattle })
	_ = member.conn.CloseNow()

	got := leader.partyUntil(func(s party.State) bool { return s.Party != nil && len(s.Party.Members) == 1 })
	if !got.Party.Members[0].Leader {
		t.Errorf("移除後 = %+v", got.Party)
	}
	again := dialAs(t, url, token)
	again.send(`{"type":"party.leave","seq":1,"data":{}}`)
	again.wantError(1, "not_in_party")

	leader.partyUntil(func(s party.State) bool { return !s.Party.InBattle })
	if got := len(characters.settled()); got != 4 {
		t.Errorf("結算 %d 次，want 4（每位角色過關與回城各一次）", got)
	}
}

// 登出視為離開隊伍。
func TestLogoutLeavesPartyInBattle(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	g, url := serveWith(t, c, newFakeCharacters(c), slowTicks)
	token := newToken()
	leader, member := dial(t, url), dialAs(t, url, token)
	formParty(t, leader, member)
	leader.send(`{"type":"party.depart","seq":3,"data":{}}`)
	leader.departure()
	member.departure()

	_, sessionID, _ := strings.Cut(token, ":")
	g.Disconnect(sessionID)
	member.wantClose(StatusLoggedOut)
	if got := leader.partyState().Party; len(got.Members) != 1 {
		t.Errorf("登出後 = %+v", got)
	}
}
