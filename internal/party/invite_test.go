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
