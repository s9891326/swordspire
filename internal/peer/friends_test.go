package peer_test

import (
	"encoding/base32"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/party"
	"github.com/s9891326/swordspire/internal/peer"
)

// friendNet 以記憶體實作 peer.FriendNetwork。
type friendNet struct{ b *browser }

func (f friendNet) Rooms(rooms []string) {
	h := f.b.hub
	h.mu.Lock()
	defer h.mu.Unlock()
	for name, members := range h.friendRooms {
		if slices.Contains(members, f.b) && !slices.Contains(rooms, name) {
			h.friendRooms[name] = slices.DeleteFunc(members, func(m *browser) bool { return m == f.b })
			f.cutRoom(name)
		}
	}
	for _, name := range rooms {
		if slices.Contains(h.friendRooms[name], f.b) {
			continue
		}
		for _, other := range h.friendRooms[name] {
			h.connectFriends(f.b, other, name)
		}
		h.friendRooms[name] = append(h.friendRooms[name], f.b)
	}
}

// connectFriends 需持有 h.mu。
func (h *hub) connectFriends(a, b *browser, room string) {
	h.last += 2
	x, y := h.last, h.last+1
	a.friendLinks[x], b.friendLinks[y] = &end{to: b, id: y, room: room}, &end{to: a, id: x, room: room}
	a.events <- func() { a.core.Node().FriendOpened(x, room) }
	b.events <- func() { b.core.Node().FriendOpened(y, room) }
}

// cutRoom 中斷這個房間的連線並通知對方；需持有 hub.mu。
func (f friendNet) cutRoom(room string) {
	for id, e := range f.b.friendLinks {
		if room == "" || e.room == room {
			delete(f.b.friendLinks, id)
			delete(e.to.friendLinks, e.id)
			e.to.events <- func() { e.to.core.Node().FriendClosed(e.id) }
		}
	}
}

func (f friendNet) Send(id int, data []byte) {
	f.b.hub.mu.Lock()
	defer f.b.hub.mu.Unlock()
	if e := f.b.friendLinks[id]; e != nil {
		e.to.events <- func() { e.to.core.Node().FriendText(e.id, data) }
	}
}

func (f friendNet) Close(id int) {
	f.b.hub.mu.Lock()
	defer f.b.hub.mu.Unlock()
	if e := f.b.friendLinks[id]; e != nil {
		delete(f.b.friendLinks, id)
		delete(e.to.friendLinks, e.id)
		e.to.events <- func() { e.to.core.Node().FriendClosed(e.id) }
	}
}

type friendList struct {
	Code     string
	Friends  []friendRow
	Outgoing []friendRow
}

type friendRow struct{ Code, Name, Status string }

func (b *browser) friends() friendList {
	b.t.Helper()
	status, data, err := b.core.Do(b.t.Context(), http.MethodGet, "/api/friends", nil)
	var out friendList
	if err != nil || status != http.StatusOK || json.Unmarshal(data, &out) != nil {
		b.t.Fatalf("好友清單 = %d %s（%v）", status, data, err)
	}
	return out
}

// friendAction 執行好友操作，回傳錯誤訊息；成功時為空。
func (b *browser) friendAction(action, code string) string {
	b.t.Helper()
	status, data, err := b.core.Do(b.t.Context(), http.MethodPost, "/api/friends/"+action, fmt.Appendf(nil, `{"name":%q}`, code))
	if err != nil {
		b.t.Fatal(err)
	}
	if status == http.StatusOK {
		return ""
	}
	return string(data)
}

func decodeCode(t *testing.T, code string) []byte {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(code)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func (b *browser) waitFriends(what string, accept func(friendList) bool) {
	b.t.Helper()
	for deadline := time.Now().Add(waitLimit); ; time.Sleep(10 * time.Millisecond) {
		list := b.friends()
		if accept(list) {
			return
		}
		if time.Now().After(deadline) {
			b.t.Fatalf("沒有等到%s：%+v", what, list)
		}
	}
}

// friendIs 接受唯一的好友名稱與狀態相符的清單。
func friendIs(name, status string) func(friendList) bool {
	return func(l friendList) bool {
		return len(l.Friends) == 1 && l.Friends[0].Name == name && l.Friends[0].Status == status
	}
}

// befriend 讓 a 與 b 互加好友並等到雙方看到對方在城鎮。
func befriend(t *testing.T, a, b *browser) {
	t.Helper()
	for _, pair := range [][2]*browser{{a, b}, {b, a}} {
		if message := pair[0].friendAction("request", pair[1].friends().Code); message != "" {
			t.Fatal(message)
		}
	}
	for _, p := range []*browser{a, b} {
		p.waitFriends("在城鎮的好友", func(l friendList) bool { return len(l.Friends) == 1 && l.Friends[0].Status == "town" })
	}
}

func TestFriends(t *testing.T) {
	h := newHub()
	saved := &disk{}
	a, b := h.open(t, "小雪", "v1", saved), h.open(t, "阿哲", "v1", &disk{})
	a.core.Node().SetRelays(true)
	code := b.friends().Code

	for input, want := range map[string]string{
		"abc": "好友碼不正確", a.friends().Code: "不能加自己",
	} {
		if got := a.friendAction("request", input); !strings.Contains(got, want) {
			t.Errorf("加入 %q = %q，want %q", input, got, want)
		}
	}
	// 只有一方加入時不成立；輸入不分大小寫、可夾帶空白。
	if got := a.friendAction("request", " "+strings.ToLower(code[:20])+" "+code[20:]); got != "" {
		t.Fatal(got)
	}
	if got := a.friendAction("request", code); !strings.Contains(got, "已經加過") {
		t.Errorf("重複加入 = %q", got)
	}
	if l := a.friends(); len(l.Friends) != 0 || len(l.Outgoing) != 1 || l.Outgoing[0].Code != code {
		t.Errorf("單方加入 = %+v", l)
	}

	b.friendAction("request", a.friends().Code)
	a.waitFriends("好友在城鎮", friendIs("阿哲", "town"))
	b.waitFriends("好友在城鎮", friendIs("小雪", "town"))
	b.send(1, "party.create", `{}`)
	a.waitFriends("好友組隊中", friendIs("阿哲", "party"))
	b.send(2, "party.depart", `{}`)
	a.waitFriends("好友爬塔中", friendIs("阿哲", "run"))

	// 名單存在存檔裡，重新開啟後仍在；沒有連上時是離線或狀態不明。
	again := newHub().open(t, "小雪", "v1", &disk{data: a.core.Export()})
	again.waitFriends("狀態不明", friendIs("阿哲", "unknown"))
	again.core.Node().SetRelays(true)
	again.waitFriends("離線", friendIs("阿哲", "offline"))

	// 刪除只影響自己的名單，對方看到離線。
	b.core.Node().SetRelays(true)
	if got := a.friendAction("remove", code); got != "" {
		t.Fatal(got)
	}
	if l := a.friends(); len(l.Friends)+len(l.Outgoing) != 0 {
		t.Errorf("刪除後 = %+v", l)
	}
	b.waitFriends("對方離線", friendIs("小雪", "offline"))
	if got := a.friendAction("remove", code); got == "" {
		t.Error("刪除不存在的好友應該失敗")
	}
}

func TestFriendImpostor(t *testing.T) {
	h := newHub()
	a, b, c := h.open(t, "小雪", "v1", &disk{}), h.open(t, "阿哲", "v1", &disk{}), h.open(t, "路人", "v1", &disk{})
	a.friendAction("request", b.friends().Code)
	// 路人算得出房間名稱並進入，但沒有好友的金鑰。
	h.mu.Lock()
	var room string
	for name := range h.friendRooms {
		room = name
	}
	h.connectFriends(c, a, room)
	link := h.last // connectFriends 給第一位參數的編號
	h.mu.Unlock()
	key := b.friends().Code
	raw, _ := json.Marshal(map[string]any{"t": "hello", "key": decodeCode(t, key), "nonce": make([]byte, 32)})
	friendNet{c}.Send(link, raw)
	friendNet{c}.Send(link, []byte(`{"t":"proof","sig":"AAAA"}`))
	friendNet{c}.Send(link, []byte(`{"t":"profile","d":{"name":"阿哲","level":1,"weapon_id":"rapier","status":"town"}}`))
	for deadline := time.Now().Add(waitLimit); ; time.Sleep(5 * time.Millisecond) {
		h.mu.Lock()
		open := len(a.friendLinks)
		h.mu.Unlock()
		if open == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("冒用的連線沒有中斷")
		}
	}
	if l := a.friends(); len(l.Friends) != 0 {
		t.Errorf("冒用者成為好友：%+v", l)
	}
}

func TestInviteFriend(t *testing.T) {
	h := newHub()
	a, b, c := h.open(t, "小雪", "v1", &disk{}), h.open(t, "阿哲", "v1", &disk{}), h.open(t, "小雪", "v1", &disk{})
	befriend(t, a, b)
	code := b.friends().Code
	invite := fmt.Sprintf(`{"name":%q}`, code)
	c.send(1, "friend.invite", invite)
	c.wantError(1, "not_friends")

	// 沒有隊伍時自動建立。
	a.send(1, "friend.invite", invite)
	created := a.party("自動建立的隊伍", size(1)).Party
	m := a.until("已邀請", func(m message) bool { return m.Type == "friend.invited" })
	if !strings.Contains(string(m.Data), `"created":true`) || !strings.Contains(string(m.Data), "阿哲（"+code[len(code)-4:]+"）") {
		t.Errorf("邀請結果 = %s", m.Data)
	}
	if created.Name != "小雪的隊伍" || created.Public {
		t.Errorf("建立的隊伍 = %+v", created)
	}
	var in party.Invitation
	m = b.until("組隊邀請", func(m message) bool { return m.Type == "friend.invitation" })
	if err := json.Unmarshal(m.Data, &in); err != nil || in.Code != created.Code || !strings.HasPrefix(in.Name, "小雪（") {
		t.Fatalf("收到的邀請 = %s（%v）", m.Data, err)
	}
	b.send(1, "party.join", fmt.Sprintf(`{"code":%q}`, in.Code))
	b.party("加入隊伍", size(2))
	a.party("好友加入", size(2))

	// 好友已在隊伍中時不能再邀請。
	a.waitFriends("好友組隊中", friendIs("阿哲", "party"))
	a.send(2, "friend.invite", invite)
	a.wantError(2, "friend_busy")
}

func TestFriendLimit(t *testing.T) {
	a := newHub().open(t, "小雪", "v1", &disk{})
	for i := range peer.MaxFriends {
		key := make([]byte, 32)
		key[0] = byte(i + 1)
		if got := a.friendAction("request", peer.FriendCode(key)); got != "" {
			t.Fatal(got)
		}
	}
	key := make([]byte, 32)
	key[0] = 200
	if got := a.friendAction("request", peer.FriendCode(key)); !strings.Contains(got, "最多") {
		t.Errorf("超過上限 = %q", got)
	}
}
