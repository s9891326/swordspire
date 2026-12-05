package party

import (
	"errors"
	"testing"
)

func TestInvite(t *testing.T) {
	s := NewService(sequence("AAAAAA", "BBBBBB"))
	leader, friend, busy := s.Connect(1), s.Connect(2), s.Connect(3)
	if err := s.Invite(leader, 2); !errors.Is(err, ErrNotInParty) {
		t.Fatalf("沒有隊伍 err = %v", err)
	}
	must(t, s.Create(leader, profile("隊長"), false))
	must(t, s.Create(busy, profile("別隊"), false))
	latest(t, leader)

	if err := s.Invite(leader, 9); !errors.Is(err, ErrOffline) {
		t.Errorf("離線 err = %v", err)
	}
	if err := s.Invite(leader, 3); !errors.Is(err, ErrBusy) {
		t.Errorf("組隊中 err = %v", err)
	}
	must(t, s.Invite(leader, 2))
	got := latest(t, friend).Invitation
	if got == nil || *got != (Invitation{Name: "隊長", Code: "AAAAAA", Floor: 1}) {
		t.Fatalf("邀請 = %+v", got)
	}

	must(t, s.Join(friend, profile("好友"), "AAAAAA"))
	if !s.InParty(2) || s.InParty(9) {
		t.Error("InParty 錯誤")
	}
	latest(t, leader)
	must(t, s.Kick(leader, "p2"))
	if err := s.Invite(leader, 2); !errors.Is(err, ErrTargetKicked) {
		t.Errorf("被移出 err = %v", err)
	}

	must(t, s.SetReady(leader, true))
	if err := depart(s, leader); err != nil {
		t.Fatal(err)
	}
	if err := s.Invite(leader, 2); !errors.Is(err, ErrInBattle) {
		t.Errorf("戰鬥中 err = %v", err)
	}
}

func TestCreateAndInvite(t *testing.T) {
	s := NewService(sequence("AAAAAA", "BBBBBB"))
	c, friend, busy := s.Connect(1), s.Connect(2), s.Connect(3)
	must(t, s.Create(busy, profile("別隊"), false))
	p := profile("隊長")
	p.Floors = []int{11, 21}

	for target, want := range map[int64]error{9: ErrOffline, 3: ErrBusy} {
		if err := s.CreateAndInvite(c, p, target, "好友"); !errors.Is(err, want) {
			t.Errorf("target %d err = %v，want %v", target, err, want)
		}
		if s.InParty(1) {
			t.Fatal("條件不符時不應建立隊伍")
		}
	}

	must(t, s.CreateAndInvite(c, p, 2, "好友"))
	created := (<-c.States()).Party
	if created == nil || created.Public || created.Floor != 21 || created.Members[0].Name != "隊長" || !created.Members[0].Leader {
		t.Fatalf("隊伍 = %+v", created)
	}
	if got := latest(t, c).Invited; got != "好友" {
		t.Errorf("Invited = %q", got)
	}
	got := latest(t, friend).Invitation
	if got == nil || *got != (Invitation{Name: "隊長", Code: created.Code, Floor: 21}) {
		t.Fatalf("邀請 = %+v", got)
	}
	if err := s.CreateAndInvite(c, p, 2, "好友"); !errors.Is(err, ErrInParty) {
		t.Errorf("已在隊伍 err = %v", err)
	}
}

func TestInviteFullParty(t *testing.T) {
	s := NewService(nil)
	clients, _ := group(t, s, MaxMembers, false)
	s.Connect(100)
	if err := s.Invite(clients[1], 100); !errors.Is(err, ErrFull) {
		t.Errorf("隊伍已滿 err = %v", err)
	}
}

func TestFriendsChanged(t *testing.T) {
	s := NewService(nil)
	c := s.Connect(1)
	s.FriendsChanged(1)
	s.FriendsChanged(2) // 離線的帳號略過
	if !latest(t, c).FriendsChanged {
		t.Error("沒有收到好友變動通知")
	}
}
