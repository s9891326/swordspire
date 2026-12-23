package peer_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/party"
)

// disconnect 中斷所有連線，雙方都會發現。
func (b *browser) disconnect() {
	b.hub.mu.Lock()
	defer b.hub.mu.Unlock()
	for id := range b.links {
		b.cut(id)
		b.events <- func() { b.core.Node().LinkClosed(id) }
	}
}

// pause 中斷所有連線並讓之後的 Join 找不到人。
func (b *browser) pause() {
	b.hub.mu.Lock()
	b.paused = true
	b.hub.mu.Unlock()
	b.disconnect()
}

// unpause 讓正在重新連線的瀏覽器連上隊長。
func (b *browser) unpause() {
	b.t.Helper()
	select {
	case code := <-b.waiting:
		b.hub.mu.Lock()
		b.paused = false
		b.hub.mu.Unlock()
		b.enter(code)
	case <-time.After(waitLimit):
		b.t.Fatal("沒有重新連線")
	}
}

// seasoned 開啟一位能連過好幾關的玩家的瀏覽器。
func (h *hub) seasoned(t *testing.T, name string, d *disk) *browser {
	t.Helper()
	first := h.open(t, name, "v1", d)
	var save map[string]json.RawMessage
	if err := json.Unmarshal(first.core.Export(), &save); err != nil {
		t.Fatal(err)
	}
	for key, raw := range save {
		var c account.Character
		if !strings.EqualFold(key, "character") {
			continue
		}
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		c.StrengthPoints, c.VitalityPoints, c.Level = 60, 60, 50
		save[key], _ = json.Marshal(c)
	}
	data, err := json.Marshal(save)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.core.Import(t.Context(), data); err != nil {
		t.Fatal(err)
	}
	return first
}

func (b *browser) character() account.Character {
	b.t.Helper()
	status, data, err := b.core.Do(b.t.Context(), http.MethodGet, "/api/character", nil)
	if err != nil || status != http.StatusOK {
		b.t.Fatalf("讀取角色 = %d %s（%v）", status, data, err)
	}
	var save struct{ Character account.Character }
	if err := json.Unmarshal(b.core.Export(), &save); err != nil {
		b.t.Fatal(err)
	}
	return save.Character
}

// rest 等待整備點。
func (b *browser) rest(cleared int) battle.Intermission {
	b.t.Helper()
	var rest battle.Intermission
	b.until("整備點", func(m message) bool {
		rest = battle.Intermission{}
		return m.Type == battle.TypeIntermission && json.Unmarshal(m.Data, &rest) == nil && rest.Cleared == cleared
	})
	return rest
}

func (b *browser) ended() battle.Update {
	b.t.Helper()
	var u battle.Update
	b.until("這趟結束", func(m message) bool {
		u = battle.Update{}
		return (m.Type == battle.TypeEvents || m.Type == battle.TypeSnapshot) && json.Unmarshal(m.Data, &u) == nil && u.Ended
	})
	return u
}

// wantBusy 等到爬塔期間的限制符合 want。隊伍狀態與戰鬥訊息分開送達，先後不一定。
func (b *browser) wantBusy(want bool) {
	b.t.Helper()
	for deadline := time.Now().Add(waitLimit); ; time.Sleep(5 * time.Millisecond) {
		status, data, err := b.core.Do(b.t.Context(), http.MethodPost, "/api/character/attributes", []byte(`{}`))
		if err != nil {
			b.t.Fatal(err)
		}
		if got := status == http.StatusConflict && strings.Contains(string(data), "in_run"); got == want {
			return
		}
		if time.Now().After(deadline) {
			b.t.Fatalf("爬塔中一直不是 %t（%d %s）", want, status, data)
		}
	}
}

func (b *browser) wantRemembered(want string) {
	b.t.Helper()
	if got, _ := b.remembered.Load().(string); got != want {
		b.t.Errorf("記住的隊伍 = %q，want %q", got, want)
	}
}

func TestRunTogether(t *testing.T) {
	h := newHub()
	host, a := h.seasoned(t, "隊長", &disk{}), h.seasoned(t, "阿甲", &disk{})
	code := gather(host, a)
	host.send(2, "party.depart", `{}`)
	gained := a.rest(1).Gained
	host.rest(1)
	if gained == nil || !gained.Saved || gained.Exp == 0 {
		t.Fatalf("隊員看到的收穫 = %+v", gained)
	}
	// 看到結算時，自己的存檔已經更新。
	if c := a.character(); c.Record.Clears != 1 || len(c.Counters) == 0 {
		t.Errorf("隊員的角色 = %+v", c)
	}
	a.wantBusy(true)
	a.wantRemembered(code)
	a.send(3, "run.equip", `{"equipment_id":999,"slot":"main_hand"}`)
	a.wantError(3, "equip_rejected")
	a.send(4, "run.return", `{}`)
	a.wantError(4, "not_leader")

	host.send(3, "run.return", `{}`)
	settlement := a.ended().Settlement
	host.ended()
	a.wantBusy(false) // 回到城鎮
	a.wantRemembered("")
	if settlement == nil || !settlement.Saved {
		t.Fatalf("隊員的結算 = %+v", settlement)
	}
	for _, b := range []*browser{host, a} {
		status, data, err := b.core.Do(t.Context(), http.MethodGet, "/api/leaderboard", nil)
		if err != nil || status != http.StatusOK || !strings.Contains(string(data), "隊長") || !strings.Contains(string(data), "阿甲") {
			t.Errorf("爬塔紀錄 = %d %s（%v）", status, data, err)
		}
	}
	if c := a.character(); c.Record.Clears == 0 {
		t.Errorf("隊員的戰鬥紀錄 = %+v", c.Record)
	}
}

func TestSettleAfterReconnect(t *testing.T) {
	h := newHub()
	host, a := h.seasoned(t, "隊長", &disk{}), h.seasoned(t, "阿甲", &disk{})
	code := gather(host, a)
	host.send(2, "party.depart", `{}`)
	a.rest(1)
	host.rest(1)
	a.wantBusy(true)
	before := a.character()

	a.pause()
	host.party("隊員離線", func(s party.State) bool { return s.Party != nil && s.Party.Members[1].Offline })
	a.wantBusy(true)
	a.wantRemembered(code)
	host.continueRun(3)
	host.rest(2)
	if c := a.character(); c.Record.Clears != before.Record.Clears {
		t.Fatalf("離線時不應收到結算：%+v", c.Record)
	}

	a.unpause()
	a.rest(2) // 接回後看到目前的整備點
	if c := a.character(); c.Record.Clears != before.Record.Clears+1 {
		t.Errorf("補送後的紀錄 = %+v，之前 %+v", c.Record, before.Record)
	}
	// 再斷線一次，已確認的結算不會重複入帳。
	a.disconnect()
	a.rest(2)
	if c := a.character(); c.Record.Clears != before.Record.Clears+1 {
		t.Errorf("重複入帳：%+v", c.Record)
	}
	host.send(900, "run.return", `{}`)
	a.ended()
}

// continueRun 在可以繼續之後前往下一關。
func (b *browser) continueRun(seq int) {
	b.t.Helper()
	for i := range 10 {
		b.send(seq+i, "run.continue", `{}`)
		m := b.until("繼續", func(m message) bool {
			return m.Type == "error" || m.Type == battle.TypeSnapshot || m.Type == battle.TypeEvents
		})
		if m.Type != "error" {
			return
		}
		if !strings.Contains(string(m.Data), "too_soon") {
			b.t.Fatalf("不能繼續：%s", m.Data)
		}
		time.Sleep(300 * time.Millisecond)
	}
	b.t.Fatal("一直不能繼續")
}

func TestReloadDuringRun(t *testing.T) {
	h := newHub()
	saved := &disk{}
	host, a := h.seasoned(t, "隊長", &disk{}), h.seasoned(t, "阿甲", saved)
	code := gather(host, a)
	host.send(2, "party.depart", `{}`)
	a.rest(1)

	a.wantBusy(true)
	a.pause()
	h.resuming = code
	again := h.open(t, "阿甲", "v1", &disk{data: a.core.Export()})
	// 隊伍狀態與整備點的先後不一定。
	inParty, resting := false, false
	again.until("接回隊伍與整備點", func(m message) bool {
		var s party.State
		if m.Type == "party.state" && json.Unmarshal(m.Data, &s) == nil {
			inParty = s.Party != nil && len(s.Party.Members) == 2
		}
		resting = resting || m.Type == battle.TypeIntermission
		return inParty && resting
	})
	again.wantBusy(true)
	again.wantRemembered(code)
	host.send(3, "run.return", `{}`)
	again.ended()
}

func TestHostGoneDuringRun(t *testing.T) {
	h := newHub()
	host, a := h.seasoned(t, "隊長", &disk{}), h.seasoned(t, "阿甲", &disk{})
	gather(host, a)
	host.send(2, "party.depart", `{}`)
	a.rest(1)
	a.wantBusy(true)
	a.pause() // 隊長關閉網頁後，隊員怎麼找都找不到
	for range 2 {
		select {
		case <-a.waiting:
		case <-time.After(waitLimit):
			t.Fatal("沒有重新連線")
		}
		a.wantBusy(true)
		a.events <- func() { a.core.Node().JoinFailed("找不到隊長") }
	}
	a.party("斷線", reason("lost"))
	a.wantBusy(false)
	a.wantRemembered("")
	a.send(5, "party.create", `{}`)
	a.party("自己的隊伍", size(1))
}

func TestAbandonReconnect(t *testing.T) {
	h := newHub()
	host, a := h.seasoned(t, "隊長", &disk{}), h.seasoned(t, "阿甲", &disk{})
	gather(host, a)
	host.send(2, "party.depart", `{}`)
	a.rest(1)
	a.wantBusy(true)
	a.pause()
	select {
	case <-a.waiting:
	case <-time.After(waitLimit):
		t.Fatal("沒有重新連線")
	}
	host.party("隊員離線", func(s party.State) bool { return s.Party != nil && s.Party.Members[1].Offline })
	a.send(5, "party.leave", `{}`)
	a.party("放棄接回", reason(party.ReasonLeft))
	a.wantBusy(false)
}
