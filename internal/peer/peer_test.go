package peer_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/s9891326/swordspire"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/local"
	"github.com/s9891326/swordspire/internal/party"
	"github.com/s9891326/swordspire/internal/pipe"
)

const waitLimit = 5 * time.Second

// hub 是記憶體內的網路，把使用同一個邀請碼的瀏覽器連在一起。
type hub struct {
	// resuming 是下一個 open 的瀏覽器要接回的隊伍，模擬重新整理網頁。
	resuming string
	mu       sync.Mutex
	last     int
	rooms    map[string][]*browser
	// friendRooms 是好友的配對房間。
	friendRooms map[string][]*browser
}

// browser 是一位玩家的瀏覽器，實作 peer.Network。連線事件依序在自己的 goroutine 送達。
type browser struct {
	t      *testing.T
	hub    *hub
	core   *local.Core
	events chan func()
	links  map[int]*end // 由 hub.mu 保護
	// friendLinks 是與好友的連線，由 hub.mu 保護。
	friendLinks map[int]*end
	ui          *pipe.Pipe
	out         chan message
	// remembered 是最後一次 Remember 的邀請碼。
	remembered atomic.Value
	// paused 為 true 時 Join 找不到人，直到 unpause；由 hub.mu 保護。
	paused bool
	// waiting 收到 paused 期間的 Join。
	waiting chan string
}

// end 是連線的對方。
type end struct {
	to   *browser
	id   int
	room string // 好友的配對房間
}

type message struct {
	Type string          `json:"type"`
	Seq  int64           `json:"seq"`
	Data json.RawMessage `json:"data"`
}

// nobody 是沒有隊長的邀請碼，加入時立即回報失敗。
const nobody = "ZZZZZZ"

func (b *browser) Host(code string) { b.enter(code) }

func (b *browser) Join(code string) {
	if code == nobody {
		b.events <- func() { b.core.Node().JoinFailed("找不到隊長") }
		return
	}
	b.enter(code)
}

func (b *browser) Joined() {}

func (b *browser) Remember(code string) { b.remembered.Store(code) }

func (b *browser) enter(code string) {
	b.hub.mu.Lock()
	defer b.hub.mu.Unlock()
	if b.paused {
		b.waiting <- code
		return
	}
	for _, other := range b.hub.rooms[code] {
		b.hub.connect(b, other)
	}
	b.hub.rooms[code] = append(b.hub.rooms[code], b)
}

// connect 需持有 h.mu。
func (h *hub) connect(a, b *browser) {
	h.last += 2
	x, y := h.last, h.last+1
	a.links[x], b.links[y] = &end{to: b, id: y}, &end{to: a, id: x}
	a.events <- func() { a.core.Node().LinkOpened(x) }
	b.events <- func() { b.core.Node().LinkOpened(y) }
}

func (b *browser) Leave() {
	b.hub.mu.Lock()
	defer b.hub.mu.Unlock()
	for code, members := range b.hub.rooms {
		b.hub.rooms[code] = slices.DeleteFunc(members, func(m *browser) bool { return m == b })
	}
	for id := range b.links {
		b.cut(id)
	}
}

// cut 中斷連線並通知對方；需持有 hub.mu。
func (b *browser) cut(id int) {
	if e := b.links[id]; e != nil {
		delete(b.links, id)
		delete(e.to.links, e.id)
		e.to.events <- func() { e.to.core.Node().LinkClosed(e.id) }
	}
}

func (b *browser) Close(id int) {
	b.hub.mu.Lock()
	defer b.hub.mu.Unlock()
	b.cut(id)
}

func (b *browser) Send(id int, data []byte) {
	b.hub.mu.Lock()
	defer b.hub.mu.Unlock()
	if e := b.links[id]; e != nil {
		e.to.events <- func() { e.to.core.Node().LinkText(e.id, data) }
	}
}

var loadContent = sync.OnceValues(func() (*content.Content, error) {
	fsys, err := swordspire.Content()
	if err != nil {
		return nil, err
	}
	return content.Load(fsys)
})

type disk struct{ data []byte }

func (d *disk) Load(context.Context) ([]byte, error) { return d.data, nil }

func (d *disk) Save(_ context.Context, data []byte) error {
	d.data = data
	return nil
}

func newHub() *hub { return &hub{rooms: map[string][]*browser{}, friendRooms: map[string][]*browser{}} }

// open 開啟一位有角色的玩家的瀏覽器。
func (h *hub) open(t *testing.T, name, version string, d *disk) *browser {
	t.Helper()
	c, err := loadContent()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	store, err := local.Open(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	b := &browser{t: t, hub: h, events: make(chan func(), 4096), links: map[int]*end{}, friendLinks: map[int]*end{}, out: make(chan message, 4096), waiting: make(chan string, 16)}
	b.core, err = local.New(ctx, c, store, local.Options{Network: b, Friends: friendNet{b}, Version: version})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			select {
			case event := <-b.events:
				event()
			case <-ctx.Done():
				return
			}
		}
	}()
	body := fmt.Sprintf(`{"name":%q,"weapon":"rapier"}`, name)
	status, data, err := b.core.Do(ctx, http.MethodPost, "/api/character", []byte(body))
	if err != nil || status != http.StatusCreated && status != http.StatusConflict {
		t.Fatalf("建立角色 = %d %s（%v）", status, data, err)
	}
	b.ui = pipe.New(func(data []byte) error {
		var m message
		if err := json.Unmarshal(data, &m); err != nil {
			return err
		}
		b.out <- m // 測試結束前都會有人讀取或有足夠的緩衝
		return nil
	}, func(int, string) {})
	if h.resuming != "" {
		b.core.Node().Resume(h.resuming)
		h.resuming = ""
	}
	served := make(chan struct{})
	go func() { defer close(served); b.core.Connect(ctx, b.ui) }()
	t.Cleanup(func() {
		b.ui.Hangup()
		<-served
		cancel()
		b.core.Close()
	})
	return b
}

func (b *browser) send(seq int, kind, data string) {
	b.ui.Receive(fmt.Appendf(nil, `{"type":%q,"seq":%d,"data":%s}`, kind, seq, data))
}

// until 讀取訊息直到 accept 接受，略過其他訊息。
func (b *browser) until(what string, accept func(message) bool) message {
	b.t.Helper()
	timeout := time.After(waitLimit)
	var last message
	for {
		select {
		case m := <-b.out:
			if accept(m) {
				return m
			}
			last = m
		case <-timeout:
			b.t.Fatalf("沒有等到%s，最後收到 %s %s", what, last.Type, last.Data)
		}
	}
}

func (b *browser) party(what string, accept func(party.State) bool) party.State {
	b.t.Helper()
	var s party.State
	b.until(what, func(m message) bool {
		s = party.State{}
		return m.Type == "party.state" && json.Unmarshal(m.Data, &s) == nil && accept(s)
	})
	return s
}

func (b *browser) wantError(seq int64, contains string) {
	b.t.Helper()
	m := b.until("錯誤："+contains, func(m message) bool { return m.Type == "error" })
	if m.Seq != seq || !strings.Contains(string(m.Data), contains) {
		b.t.Fatalf("錯誤 = %d %s，want %d %s", m.Seq, m.Data, seq, contains)
	}
}

// size 接受有 n 位成員的隊伍。
func size(n int) func(party.State) bool {
	return func(s party.State) bool { return s.Party != nil && len(s.Party.Members) == n }
}

func reason(want party.Reason) func(party.State) bool {
	return func(s party.State) bool { return s.Party == nil && s.Reason == want }
}

// gather 讓 members 都加入 host 的隊伍，回傳邀請碼。
func gather(host *browser, members ...*browser) string {
	host.t.Helper()
	host.send(1, "party.create", `{"name":"試煉隊","description":"慢慢來"}`)
	code := host.party("建立隊伍", size(1)).Party.Code
	for i, m := range members {
		m.send(1, "party.join", fmt.Sprintf(`{"code":%q}`, strings.ToLower(code)))
		m.party("加入隊伍", size(i+2))
		host.party("隊員加入", size(i+2))
	}
	return code
}

func TestTownParty(t *testing.T) {
	h := newHub()
	host, a, b := h.open(t, "隊長", "v1", &disk{}), h.open(t, "阿甲", "v1", &disk{}), h.open(t, "阿乙", "v1", &disk{})
	gather(host, a, b)

	a.send(2, "chat.send", `{"text":"你好"}`)
	host.until("聊天", func(m message) bool { return m.Type == "chat.messages" && strings.Contains(string(m.Data), "你好") })
	a.send(3, "party.mode", `{"mode":"defend"}`)
	s := host.party("甲改模式", func(s party.State) bool { return s.Party != nil && s.Party.Members[1].Mode == "defend" })

	// 隊員不能操作隊長的功能，也不能在隊長的瀏覽器單人出戰。
	a.send(4, "party.kick", `{"member_id":"p1"}`)
	a.wantError(4, "not_leader")
	a.send(5, "battle.start", `{}`)
	a.wantError(5, "not_leader")

	host.send(2, "party.kick", fmt.Sprintf(`{"member_id":%q}`, s.Party.Members[2].ID))
	b.party("被移出", reason(party.ReasonKicked))
	b.send(2, "party.join", fmt.Sprintf(`{"code":%q}`, s.Party.Code))
	b.wantError(2, party.ErrKicked.Error())

	a.send(6, "party.leave", `{}`)
	a.party("離開", reason(party.ReasonLeft))
	host.party("只剩隊長", size(1))
	// 回到自己的城鎮後可以自己開隊伍。
	a.send(7, "party.create", `{}`)
	a.party("自己的隊伍", size(1))
}

func TestHostLeaves(t *testing.T) {
	h := newHub()
	host, a := h.open(t, "隊長", "v1", &disk{}), h.open(t, "阿甲", "v1", &disk{})
	gather(host, a)
	host.send(2, "party.leave", `{}`)
	host.party("離開", reason(party.ReasonLeft))
	a.party("解散", reason(party.ReasonDisbanded))

	gather(host, a)
	host.Leave() // 關閉網頁：連線直接中斷
	a.party("斷線", reason("lost"))
}

func TestGuestDisconnects(t *testing.T) {
	h := newHub()
	host, a := h.open(t, "隊長", "v1", &disk{}), h.open(t, "阿甲", "v1", &disk{})
	gather(host, a)
	a.Leave()
	host.party("隊員斷線", size(1))
}

func TestJoinRejected(t *testing.T) {
	h := newHub()
	saved := &disk{}
	host := h.open(t, "隊長", "v1", saved)
	code := gather(host)
	join := fmt.Sprintf(`{"code":%q}`, code)

	old := h.open(t, "舊版", "v0", &disk{})
	old.send(1, "party.join", join)
	old.wantError(1, "遊戲版本不同")

	same := h.open(t, "隊長", "v1", &disk{data: saved.data})
	same.send(1, "party.join", join)
	same.wantError(1, "相同的存檔")

	a := h.open(t, "阿甲", "v1", &disk{})
	a.send(1, "party.join", `{"code":"xx"}`)
	a.wantError(1, "party_not_found")
	a.send(2, "party.join", `{"code":"ZZZZZZ"}`)
	a.wantError(2, "找不到隊長")
	// 尋找途中取消。
	a.send(3, "party.join", `{"code":"YYYYYY"}`)
	a.send(4, "party.leave", `{}`)
	a.party("取消", reason(party.ReasonLeft))
	a.send(5, "party.join", join)
	a.party("加入", size(2))
}

func TestTransfer(t *testing.T) {
	h := newHub()
	host, a, b := h.open(t, "隊長", "v1", &disk{}), h.open(t, "阿甲", "v1", &disk{}), h.open(t, "阿乙", "v1", &disk{})
	old := gather(host, a, b)
	b.send(2, "party.mode", `{"mode":"defend"}`)
	s := host.party("乙改模式", func(s party.State) bool { return s.Party != nil && s.Party.Members[2].Mode == "defend" })

	host.send(5, "party.transfer", fmt.Sprintf(`{"member_id":%q}`, s.Party.Members[1].ID))
	for _, p := range []*browser{host, a, b} {
		s := p.party("新的隊伍", func(s party.State) bool {
			if s.Party == nil {
				t.Errorf("轉移過程中不應顯示離開隊伍：%+v", s)
				return false
			}
			ready := len(s.Party.Members) == 3 && slices.ContainsFunc(s.Party.Members, func(m party.Member) bool {
				return m.Name == "阿乙" && m.Mode == "defend" // 模式跟著帶過去
			})
			return s.Party.Code != old && ready
		})
		if m := s.Party.Members[0]; m.Name != "阿甲" || !m.Leader || s.Party.Name != "試煉隊" || s.Party.Description != "慢慢來" {
			t.Errorf("轉移後 = %+v", s.Party)
		}
	}
	host.send(6, "party.kick", `{"member_id":"p1"}`)
	host.wantError(6, "not_leader")
}

func TestTransferToMissingMember(t *testing.T) {
	h := newHub()
	host, a := h.open(t, "隊長", "v1", &disk{}), h.open(t, "阿甲", "v1", &disk{})
	gather(host, a)
	host.send(2, "party.transfer", `{"member_id":"p9"}`)
	host.wantError(2, party.ErrNoMember.Error())
}
