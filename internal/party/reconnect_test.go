package party

import (
	"errors"
	"testing"
)

// departed 建立 n 人隊伍並出發。
func departed(t *testing.T, s *Service, n int) ([]*Client, *Departure) {
	t.Helper()
	clients, _ := group(t, s, n, false)
	for _, c := range clients {
		must(t, s.SetReady(c, true))
	}
	d, err := s.Depart(clients[0])
	must(t, err)
	return clients, d
}

func TestDisconnectInBattleKeepsSeat(t *testing.T) {
	s := NewService(nil)
	clients, d := departed(t, s, 3)

	// 隊長斷線：保留位置，隊長轉給在線成員。
	s.Disconnect(clients[0])
	got := latest(t, clients[1]).Party
	if len(got.Members) != 3 || !got.Members[0].Offline || leaderOf(got) != "角色2" {
		t.Fatalf("隊長斷線後 = %+v", got)
	}
	if err := s.Transfer(clients[1], got.Members[0].ID); !errors.Is(err, ErrNoMember) {
		t.Errorf("轉移給離線成員 = %v", err)
	}

	again := s.Connect(1)
	back := latest(t, again).Party
	if back == nil || back.You != "p1" || !back.InBattle || back.Members[0].Offline || leaderOf(back) != "角色2" {
		t.Fatalf("重連後 = %+v", back)
	}
	must(t, s.Leave(again))

	// 戰鬥結束後位置仍保留到時限為止，期間不能出發。
	s.Disconnect(clients[2])
	d.Finish()
	if got := latest(t, clients[1]).Party; got.InBattle || !got.Members[1].Offline {
		t.Fatalf("結束後 = %+v", got)
	}
	must(t, s.SetReady(clients[1], true))
	if err := depart(s, clients[1]); !errors.Is(err, ErrNotReady) {
		t.Errorf("有離線成員時出發 = %v", err)
	}
	s.Expire(2) // 在線帳號無作用
	s.Expire(3)
	if got := latest(t, clients[1]).Party; len(got.Members) != 1 {
		t.Fatalf("超過時限後 = %+v", got)
	}
	s.Expire(3) // 重複呼叫無作用
}

// 同帳號的新連線在舊連線被發現中斷前到達時，直接接手位置。
func TestReplaceInBattleTakesSeat(t *testing.T) {
	s := NewService(nil)
	clients, _ := departed(t, s, 2)
	newer := s.Connect(2)
	if got := latest(t, newer).Party; got == nil || got.You != "p2" || got.Members[1].Offline {
		t.Fatalf("接手後 = %+v", got)
	}
	if err := s.Leave(clients[1]); !errors.Is(err, ErrStale) {
		t.Errorf("舊連線離開 = %v", err)
	}
	s.Disconnect(clients[1])
	s.Expire(2)
	if !s.Joined(newer) {
		t.Error("舊連線中斷與過期不應移除新連線")
	}
}

func TestAllOffline(t *testing.T) {
	s := NewService(sequence("AAAAAA"))
	clients, d := departed(t, s, 2)
	s.Disconnect(clients[0])
	s.Disconnect(clients[1])
	d.Finish()

	// 第一個回來的成員接任隊長。
	again := s.Connect(2)
	if got := latest(t, again).Party; leaderOf(got) != "角色2" || !got.Members[0].Offline {
		t.Fatalf("重連後 = %+v", got)
	}
	s.Disconnect(again) // 戰鬥已結束：直接離開
	s.Expire(1)
	if err := s.Join(s.Connect(9), profile("路人"), "AAAAAA"); !errors.Is(err, ErrNotFound) {
		t.Errorf("全員離開後 = %v", err)
	}
}

func TestQuitAndKickOffline(t *testing.T) {
	s := NewService(nil)
	clients, d := departed(t, s, 3)
	// 登出不保留位置。
	s.Quit(clients[0])
	if got := latest(t, clients[1]).Party; len(got.Members) != 2 || leaderOf(got) != "角色2" {
		t.Fatalf("登出後 = %+v", got)
	}
	s.Disconnect(clients[2])
	d.Finish()
	must(t, s.Kick(clients[1], "p3"))
	if got := latest(t, clients[1]).Party; len(got.Members) != 1 {
		t.Fatalf("移出離線成員後 = %+v", got)
	}
}

// 跟不上進度的連線在戰鬥中視為斷線。
func TestSlowClientInBattleKeepsSeat(t *testing.T) {
	s := NewService(nil)
	clients, _ := departed(t, s, 3)
	slow, active := clients[2], clients[:2]
	latest(t, slow)
	// 前兩人互相轉移隊長，直到第三人的緩衝塞滿。
	for i := range clientBuffer + 1 {
		must(t, s.Transfer(active[i%2], []string{"p2", "p1"}[i%2]))
		latest(t, active[0])
		latest(t, active[1])
	}
	for range slow.States() { // 緩衝讀完後 channel 關閉
	}
	must(t, s.Transfer(active[1], "p1"))
	if got := latest(t, active[0]).Party; len(got.Members) != 3 || !got.Members[2].Offline {
		t.Errorf("成員 = %+v", got.Members)
	}
}
