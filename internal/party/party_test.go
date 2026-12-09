package party

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/s9891326/swordspire/internal/combat"
)

// sequence 依序產生可預期的邀請碼。
func sequence(codes ...string) func() string {
	return func() string {
		code := codes[0]
		codes = codes[1:]
		return code
	}
}

func profile(name string, floors ...int) Profile {
	return Profile{Name: name, Level: 1, Weapon: "劍", Floors: floors}
}

// latest 讀完 c 目前累積的訊息並回傳最後一則。
func latest(t *testing.T, c *Client) State {
	t.Helper()
	var last State
	got := false
	for {
		select {
		case s, ok := <-c.States():
			if !ok {
				t.Fatal("channel 已關閉")
			}
			last, got = s, true
		default:
			if !got {
				t.Fatal("沒有收到訊息")
			}
			return last
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// group 建立一支 n 人隊伍，第一位是隊長。
func group(t *testing.T, s *Service, n int, public bool) ([]*Client, string) {
	t.Helper()
	clients := make([]*Client, n)
	var code string
	for i := range clients {
		clients[i] = s.Connect(int64(i + 1))
		name := fmt.Sprintf("角色%d", i+1)
		if i == 0 {
			must(t, s.Create(clients[0], profile(name), public))
			code = latest(t, clients[0]).Party.Code
			continue
		}
		must(t, s.Join(clients[i], profile(name), code))
	}
	return clients, code
}

// depart 出發並只回傳錯誤。
func depart(s *Service, c *Client) error {
	_, err := s.Depart(c)
	return err
}

func leaderOf(p *Party) string {
	for _, m := range p.Members {
		if m.Leader {
			return m.Name
		}
	}
	return ""
}

func TestRandomCode(t *testing.T) {
	for range 100 {
		code := randomCode()
		if len(code) != CodeLength || strings.Trim(code, codeAlphabet) != "" {
			t.Fatalf("邀請碼 %q 格式錯誤", code)
		}
	}
}

func TestCreateAndJoin(t *testing.T) {
	// 第二次建立先抽到重複的邀請碼。
	s := NewService(sequence("AAAAAA", "AAAAAA", "BBBBBB"))
	clients, code := group(t, s, MaxMembers, false)
	if code != "AAAAAA" {
		t.Fatalf("code = %q", code)
	}
	for i, c := range clients {
		p := latest(t, c).Party
		if len(p.Members) != MaxMembers || p.You != fmt.Sprintf("p%d", i+1) || leaderOf(p) != "角色1" || p.Floor != 1 {
			t.Errorf("成員 %d 看到 %+v", i, p)
		}
	}

	seventh := s.Connect(100)
	if err := s.Join(seventh, profile("第七人"), code); !errors.Is(err, ErrFull) {
		t.Errorf("第 7 人 = %v，want ErrFull", err)
	}
	if err := s.Join(seventh, profile("第七人"), "ZZZZZZ"); !errors.Is(err, ErrNotFound) {
		t.Errorf("錯誤邀請碼 = %v", err)
	}
	if err := s.Create(clients[1], profile("角色2"), false); !errors.Is(err, ErrInParty) {
		t.Errorf("隊伍中建立 = %v", err)
	}
	if err := s.Join(clients[1], profile("角色2"), code); !errors.Is(err, ErrInParty) {
		t.Errorf("隊伍中加入 = %v", err)
	}
	must(t, s.Create(seventh, profile("第七人"), false))
	if got := latest(t, seventh).Party.Code; got != "BBBBBB" {
		t.Errorf("重複邀請碼應重抽，得到 %q", got)
	}
	// 邀請碼不分大小寫、忽略前後空白。
	must(t, s.Leave(clients[5]))
	must(t, s.Join(clients[5], profile("角色6"), " bbbbbb "))
}

func TestCreateWithInfo(t *testing.T) {
	tests := []struct {
		name     string
		info     Info
		wantName string
		wantDesc string
		wantErr  error
	}{
		{"留空用預設名稱", Info{}, "甲的隊伍", "", nil},
		{"去掉前後空白", Info{Name: "  爬塔練功  ", Description: " 新手歡迎 "}, "爬塔練功", "新手歡迎", nil},
		{"名稱上限", Info{Name: strings.Repeat("字", MaxNameRunes)}, strings.Repeat("字", MaxNameRunes), "", nil},
		{"名稱太長", Info{Name: strings.Repeat("字", MaxNameRunes+1)}, "", "", ErrBadInfo},
		{"簡介太長", Info{Description: strings.Repeat("字", MaxDescriptionRunes+1)}, "", "", ErrBadInfo},
		{"控制字元", Info{Name: "a\nb"}, "", "", ErrBadInfo},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewService(sequence("AAAAAA"))
			c := s.Connect(1)
			err := s.CreateWithInfo(c, profile("甲"), true, tt.info)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v，want %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			got := latest(t, c).Party
			if got.Name != tt.wantName || got.Description != tt.wantDesc {
				t.Errorf("Party = %q / %q", got.Name, got.Description)
			}
			if l := s.List(0); len(l) != 1 || l[0].Name != tt.wantName || l[0].Description != tt.wantDesc {
				t.Errorf("List = %+v", l)
			}
		})
	}
}

func TestList(t *testing.T) {
	s := NewService(sequence("PUB111", "PRIV11", "PUB611"))
	a, b, c := s.Connect(1), s.Connect(2), s.Connect(3)
	must(t, s.Create(a, profile("甲"), true))
	must(t, s.Create(b, profile("乙"), false))
	must(t, s.Create(c, profile("丙", 6), true))
	must(t, s.SetFloor(c, 6))

	codes := func(floor int) []string {
		var out []string
		for _, p := range s.List(floor) {
			out = append(out, p.Code)
		}
		return out
	}
	tests := []struct {
		floor int
		want  []string
	}{
		{0, []string{"PUB111", "PUB611"}},
		{1, []string{"PUB111"}},
		{6, []string{"PUB611"}},
		{11, nil},
	}
	for _, tt := range tests {
		if got := codes(tt.floor); !slices.Equal(got, tt.want) {
			t.Errorf("List(%d) = %v，want %v", tt.floor, got, tt.want)
		}
	}
	if got := s.List(1)[0]; got != (Summary{Code: "PUB111", Name: "甲的隊伍", Floor: 1, Leader: "甲", Members: 1, Max: MaxMembers}) {
		t.Errorf("Summary = %+v", got)
	}
	// 可直接加入列表中的隊伍。
	d := s.Connect(4)
	must(t, s.Join(d, profile("丁"), s.List(1)[0].Code))
	// 滿員的隊伍不列出。
	for i := range MaxMembers - 2 {
		must(t, s.Join(s.Connect(int64(10+i)), profile("路人"), "PUB111"))
	}
	if got := codes(0); !slices.Equal(got, []string{"PUB611"}) {
		t.Errorf("滿員後 = %v", got)
	}
}

func TestLeaderOnly(t *testing.T) {
	s := NewService(nil)
	clients, _ := group(t, s, 3, false)
	member := clients[1]
	ops := map[string]func() error{
		"踢人":    func() error { return s.Kick(member, "p3") },
		"轉移隊長":  func() error { return s.Transfer(member, "p3") },
		"選起始層":  func() error { return s.SetFloor(member, 1) },
		"出發":    func() error { _, err := s.Depart(member); return err },
		"隊長踢自己": func() error { return s.Kick(clients[0], "p1") },
		"踢不存在":  func() error { return s.Kick(clients[0], "p9") },
		"轉給自己":  func() error { return s.Transfer(clients[0], "p1") },
	}
	for name, op := range ops {
		want := ErrNotLeader
		if name == "隊長踢自己" || name == "踢不存在" || name == "轉給自己" {
			want = ErrNoMember
		}
		if err := op(); !errors.Is(err, want) {
			t.Errorf("%s = %v，want %v", name, err, want)
		}
	}
	outsider := s.Connect(50)
	for _, err := range []error{
		s.Leave(outsider), s.SetMode(outsider, combat.ModeAttack), s.Kick(outsider, "p1"),
		s.Transfer(outsider, "p1"), s.SetFloor(outsider, 1), depart(s, outsider),
	} {
		if !errors.Is(err, ErrNotInParty) {
			t.Errorf("隊伍外操作 = %v", err)
		}
	}
}

func TestKickAndTransfer(t *testing.T) {
	s := NewService(nil)
	clients, code := group(t, s, 3, true)

	must(t, s.Transfer(clients[0], "p2"))
	if got := leaderOf(latest(t, clients[2]).Party); got != "角色2" {
		t.Fatalf("隊長 = %q", got)
	}
	if err := s.Kick(clients[0], "p3"); !errors.Is(err, ErrNotLeader) {
		t.Errorf("原隊長踢人 = %v", err)
	}
	must(t, s.Kick(clients[1], "p3"))
	if got := latest(t, clients[2]); got.Party != nil || got.Reason != ReasonKicked {
		t.Errorf("被踢者收到 %+v", got)
	}
	if got := latest(t, clients[0]).Party; len(got.Members) != 2 {
		t.Errorf("成員 = %+v", got.Members)
	}
	if err := s.Join(clients[2], profile("角色3"), code); !errors.Is(err, ErrKicked) {
		t.Errorf("被踢後再加入 = %v", err)
	}
}

func TestDepart(t *testing.T) {
	s := NewService(nil)
	clients, _ := group(t, s, 3, false)
	leader := clients[0]

	if err := depart(s, clients[1]); !errors.Is(err, ErrNotLeader) {
		t.Fatalf("非隊長出發 = %v", err)
	}
	// 不需要先準備，隊長可直接出發。
	must(t, depart(s, leader))
	for _, c := range clients {
		if got := latest(t, c); got.Reason != ReasonDeparted || !got.Party.InBattle {
			t.Errorf("出發通知 = %+v", got)
		}
	}
}

func TestBattleModes(t *testing.T) {
	s := NewService(nil)
	clients, _ := group(t, s, 2, false)
	leader, member := clients[0], clients[1]
	if got := latest(t, leader).Party.Members; got[0].Mode != combat.ModeAttack || got[1].Mode != combat.ModeAttack {
		t.Fatalf("預設模式 = %+v", got)
	}
	if err := s.SetMode(member, "idle"); !errors.Is(err, ErrBadMode) {
		t.Errorf("未知模式 = %v", err)
	}
	if err := s.SetMode(s.Connect(9), combat.ModeDefend); !errors.Is(err, ErrNotInParty) {
		t.Errorf("不在隊伍 = %v", err)
	}
	for _, c := range clients {
		must(t, s.SetMode(c, combat.ModeDefend))
	}
	if err := depart(s, leader); !errors.Is(err, ErrNoAttacker) {
		t.Fatalf("全員自動防禦 = %v", err)
	}
	must(t, s.SetMode(leader, combat.ModeAttack))
	d, err := s.Depart(leader)
	must(t, err)
	want := []Departing{{1, combat.ModeAttack}, {2, combat.ModeDefend}}
	if !slices.Equal(d.Members, want) {
		t.Errorf("出發成員 = %+v", d.Members)
	}
}

func TestInBattle(t *testing.T) {
	s := NewService(sequence("AAAAAA"))
	clients, code := group(t, s, 3, true)
	leader, member := clients[0], clients[1]
	d, err := s.Depart(leader)
	must(t, err)
	if !latest(t, member).Party.InBattle {
		t.Error("出發後應在戰鬥中")
	}

	outsider := s.Connect(9)
	rejected := map[string]error{
		"出發":  depart(s, leader),
		"改模式": s.SetMode(member, combat.ModeDefend),
		"踢人":  s.Kick(leader, "p2"),
		"選層":  s.SetFloor(leader, 1),
		"加入":  s.Join(outsider, profile("外人"), code),
	}
	for name, err := range rejected {
		if !errors.Is(err, ErrInBattle) {
			t.Errorf("戰鬥中%s = %v", name, err)
		}
	}
	if got := s.List(0); len(got) != 0 {
		t.Errorf("戰鬥中不應列出：%v", got)
	}
	must(t, s.Transfer(leader, "p2"))
	must(t, s.Leave(clients[2]))
	latest(t, leader)

	d.Finish()
	got := latest(t, leader)
	if got.Reason != ReasonReturned || got.Party.InBattle || len(got.Party.Members) != 2 {
		t.Errorf("回城 = %+v", got)
	}
	d.Abort() // 只有第一次有作用
	select {
	case extra := <-leader.States():
		t.Errorf("重複結束仍送出 %+v", extra)
	default:
	}
	must(t, s.Join(outsider, profile("外人"), code))
}

// 戰鬥中全員離開後，結束戰鬥不再通知任何人。
func TestFinishAfterDisband(t *testing.T) {
	s := NewService(nil)
	clients, _ := group(t, s, 1, false)
	d, err := s.Depart(clients[0])
	must(t, err)
	must(t, s.Leave(clients[0]))
	latest(t, clients[0])
	d.Finish()
	if len(clients[0].ch) != 0 {
		t.Error("已離開的成員不應收到通知")
	}
}

func TestFloors(t *testing.T) {
	s := NewService(sequence("AAAAAA"))
	a, b, c := s.Connect(1), s.Connect(2), s.Connect(3)
	must(t, s.Create(a, profile("甲", 11, 6), false))
	if got := latest(t, a).Party.Floors; !slices.Equal(got, []int{1, 6, 11}) {
		t.Fatalf("單人可選 = %v", got)
	}
	must(t, s.Join(b, profile("乙", 6), "AAAAAA"))
	if got := latest(t, a).Party.Floors; !slices.Equal(got, []int{1, 6}) {
		t.Fatalf("兩人可選 = %v", got)
	}
	for _, floor := range []int{0, 2, 11} {
		if err := s.SetFloor(a, floor); !errors.Is(err, ErrFloorLocked) {
			t.Errorf("SetFloor(%d) = %v，want ErrFloorLocked", floor, err)
		}
	}
	must(t, s.SetFloor(a, 6))
	if got := latest(t, a).Party; got.Floor != 6 {
		t.Errorf("換層後 = %+v", got)
	}
	if err := s.Join(c, profile("丙"), "AAAAAA"); !errors.Is(err, ErrFloorLocked) {
		t.Errorf("未解鎖者加入 = %v", err)
	}
}

// 回城後更新的角色資料讓隊伍不必重組就能選新解鎖的起始關（PTY-03）。
func TestRefresh(t *testing.T) {
	s := NewService(nil)
	clients, _ := group(t, s, 2, false)
	leader, member := clients[0], clients[1]
	latest(t, leader)
	latest(t, member)

	// 戰鬥中更新不廣播，回城時一併送出。
	d, err := s.Depart(leader)
	must(t, err)
	latest(t, leader)
	latest(t, member)
	s.Refresh(1, Profile{Name: "角色1", Level: 5, Weapon: "細劍", Floors: []int{11}})
	s.Refresh(2, Profile{Name: "角色2", Level: 4, Weapon: "劍", Floors: []int{11}})
	select {
	case extra := <-leader.States():
		t.Fatalf("戰鬥中不應廣播：%+v", extra)
	default:
	}
	if err := s.SetFloor(leader, 11); !errors.Is(err, ErrInBattle) {
		t.Fatalf("戰鬥中選層 = %v", err)
	}
	d.Finish()
	got := latest(t, member)
	if got.Reason != ReasonReturned || !slices.Equal(got.Party.Floors, []int{1, 11}) {
		t.Fatalf("回城 = %+v", got)
	}
	want := []Member{
		{ID: "p1", Name: "角色1", Level: 5, Weapon: "細劍", Mode: combat.ModeAttack, Leader: true},
		{ID: "p2", Name: "角色2", Level: 4, Weapon: "劍", Mode: combat.ModeAttack},
	}
	if !slices.Equal(got.Party.Members, want) {
		t.Errorf("成員 = %+v，want %+v", got.Party.Members, want)
	}
	must(t, s.SetFloor(leader, 11))

	// 在城鎮更新立即廣播；選定的起始關不再可選時回到第 1 關；不在隊伍中的帳號無作用。
	latest(t, leader)
	s.Refresh(2, Profile{Name: "角色2", Level: 6, Weapon: "劍"})
	if got := latest(t, leader).Party; got.Members[1].Level != 6 || !slices.Equal(got.Floors, []int{1}) || got.Floor != 1 {
		t.Errorf("城鎮更新 = %+v", got)
	}
	s.Refresh(9, profile("外人", 11))
	select {
	case extra := <-leader.States():
		t.Errorf("外人更新仍廣播：%+v", extra)
	default:
	}
}

func TestLeaveAndDisconnect(t *testing.T) {
	s := NewService(sequence("AAAAAA"))
	clients, code := group(t, s, 3, true)

	// 隊長離線時交給最早加入的成員。
	s.Disconnect(clients[0])
	if got := latest(t, clients[2]).Party; leaderOf(got) != "角色2" || len(got.Members) != 2 {
		t.Fatalf("隊長離線後 = %+v", got)
	}
	must(t, s.Leave(clients[1]))
	if got := latest(t, clients[1]); got.Party != nil || got.Reason != ReasonLeft {
		t.Errorf("離開者收到 %+v", got)
	}
	if got := leaderOf(latest(t, clients[2]).Party); got != "角色3" {
		t.Errorf("隊長 = %q", got)
	}
	// 最後一人離開後隊伍消失。
	must(t, s.Leave(clients[2]))
	if err := s.Join(clients[2], profile("角色3"), code); !errors.Is(err, ErrNotFound) {
		t.Errorf("加入已解散的隊伍 = %v", err)
	}
	if got := s.List(0); len(got) != 0 {
		t.Errorf("列表 = %v", got)
	}
}

func TestReplacedClient(t *testing.T) {
	s := NewService(nil)
	clients, code := group(t, s, 2, false)
	newer := s.Connect(1)

	if got := latest(t, clients[1]).Party; len(got.Members) != 1 || leaderOf(got) != "角色2" {
		t.Fatalf("被取代後 = %+v", got)
	}
	if err := s.Create(clients[0], profile("舊"), false); !errors.Is(err, ErrStale) {
		t.Errorf("舊連線建立 = %v", err)
	}
	if err := s.Leave(clients[0]); !errors.Is(err, ErrStale) {
		t.Errorf("舊連線離開 = %v", err)
	}
	must(t, s.Join(newer, profile("角色1"), code))
	// 舊連線中斷不影響新連線。
	s.Disconnect(clients[0])
	if got := latest(t, clients[1]).Party; len(got.Members) != 2 {
		t.Errorf("舊連線中斷後 = %+v", got)
	}
	s.Disconnect(clients[0]) // 重複中斷無作用
}

func TestSlowClientRemoved(t *testing.T) {
	s := NewService(nil)
	clients, _ := group(t, s, 2, false)
	leader, slow := clients[0], clients[1]
	latest(t, slow)
	for i := range clientBuffer + 1 {
		must(t, s.SetMode(leader, []combat.Mode{combat.ModeAttack, combat.ModeDefend}[i%2]))
		latest(t, leader)
	}
	n := 0
	for range slow.States() { // 緩衝讀完後 channel 關閉
		n++
	}
	if n != clientBuffer {
		t.Errorf("收到 %d 則", n)
	}
	must(t, s.SetMode(leader, combat.ModeAttack))
	if got := latest(t, leader).Party; len(got.Members) != 1 {
		t.Errorf("成員 = %+v", got.Members)
	}
	s.Disconnect(slow) // 不重複關閉
}

// 6 人同時操作隊伍，由 go test -race 檢查資料競爭。
func TestConcurrentOperations(t *testing.T) {
	s := NewService(nil)
	clients, code := group(t, s, MaxMembers, true)
	var readers, writers sync.WaitGroup
	for i, c := range clients {
		readers.Go(func() {
			for range c.States() {
			}
		})
		writers.Go(func() {
			for n := range 200 {
				// 有些操作依時序被拒絕，只要求不出錯或損壞狀態。
				_ = s.SetMode(c, []combat.Mode{combat.ModeAttack, combat.ModeDefend}[n%2])
				_ = s.Transfer(c, fmt.Sprintf("p%d", n%MaxMembers+1))
				_ = s.SetFloor(c, 1)
				if d, err := s.Depart(c); err == nil {
					d.Finish()
				}
				_ = s.List(0)
				if n%20 == i {
					_ = s.Leave(c)
					_ = s.Join(c, profile("角色"), code)
				}
			}
		})
	}
	writers.Wait()
	for _, c := range clients {
		s.Disconnect(c)
		// 跟不上而在戰鬥中被移除的連線會保留位置（斷線重連），讓保留到期。
		s.Expire(c.account)
	}
	readers.Wait()
	if len(s.teams) != 0 || len(s.joined) != 0 || len(s.clients) != 0 {
		t.Errorf("全部中斷後仍有狀態：%d 隊、%d 成員、%d 連線", len(s.teams), len(s.joined), len(s.clients))
	}
}

func TestRunLeaderAndMode(t *testing.T) {
	s := NewService(sequence("AAAAAA"))
	clients, _ := group(t, s, 2, false)
	leader, member := clients[0], clients[1]
	if !s.IsLeader(leader) || s.IsLeader(member) || s.IsLeader(s.Connect(9)) {
		t.Error("只有隊長是隊長，不在隊伍中的不是")
	}
	// 還沒出發時不能用整備點的改模式。
	if err := s.SetRunMode(member, combat.ModeDefend); !errors.Is(err, ErrNotInBattle) {
		t.Errorf("城鎮改整備點模式 = %v，want ErrNotInBattle", err)
	}
	d, err := s.Depart(leader)
	must(t, err)
	if d.Floor != 1 {
		t.Errorf("起始層 = %d", d.Floor)
	}
	must(t, s.SetRunMode(member, combat.ModeDefend))
	state := latest(t, leader).Party
	if got := state.Members[1].Mode; got != combat.ModeDefend {
		t.Errorf("整備點改模式後 = %q", got)
	}
	if err := s.SetRunMode(member, "other"); !errors.Is(err, ErrBadMode) {
		t.Errorf("未知模式 = %v", err)
	}
	if err := s.SetRunMode(s.Connect(9), combat.ModeAttack); !errors.Is(err, ErrNotInParty) {
		t.Errorf("不在隊伍中 = %v", err)
	}
	// 隊長轉移後，新隊長才是決定者。
	must(t, s.Transfer(leader, state.Members[1].ID))
	if s.IsLeader(leader) || !s.IsLeader(member) {
		t.Error("轉移後應由新隊長決定")
	}
	d.Finish()
}
