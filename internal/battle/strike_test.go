package battle

import (
	"testing"

	"github.com/s9891326/swordspire/internal/combat"
)

func TestStrikes(t *testing.T) {
	hit := func(target string, damage int) combat.Event {
		return combat.Event{Kind: combat.EventHit, ActorID: "m1", TargetID: target, Damage: damage}
	}
	parried := combat.Event{Kind: combat.EventParried, ActorID: "m1", TargetID: "p1"}
	dodged := combat.Event{Kind: combat.EventDodged, ActorID: "m1", TargetID: "p1"}
	tests := []struct {
		name   string
		events []combat.Event
		want   Strike
	}{
		{"單次命中", []combat.Event{hit("p1", 7)}, Strike{Name: "撲咬", TargetID: "p1", Damage: 7, Outcome: strikeHit}},
		{"多段累加", []combat.Event{hit("p1", 7), hit("p1", 5)}, Strike{Name: "撲咬", TargetID: "p1", Damage: 12, Outcome: strikeHit}},
		{"多名目標不標對象", []combat.Event{hit("p1", 7), hit("p2", 5)}, Strike{Name: "撲咬", Damage: 12, Outcome: strikeHit}},
		{"被招架", []combat.Event{parried}, Strike{Name: "撲咬", TargetID: "p1", Outcome: strikeParried}},
		{"被迴避後命中算命中", []combat.Event{dodged, hit("p1", 3)}, Strike{Name: "撲咬", TargetID: "p1", Damage: 3, Outcome: strikeHit}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newStrikes()
			s.started("m1")
			for _, e := range tt.events {
				s.resolved(e, "撲咬")
			}
			if got := s.of("m1"); got == nil || *got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestStrikesKeepPreviousUntilResolved(t *testing.T) {
	s := newStrikes()
	if s.of("m1") != nil {
		t.Fatal("還沒出手應為 nil")
	}
	s.started("m1")
	s.resolved(combat.Event{Kind: combat.EventHit, ActorID: "m1", TargetID: "p1", Damage: 7}, "撲咬")
	s.started("m1")
	if got := s.of("m1"); got == nil || got.Damage != 7 {
		t.Fatalf("新攻擊判定前應保留上一次：%+v", got)
	}
	s.resolved(combat.Event{Kind: combat.EventHit, ActorID: "m1", TargetID: "p2", Damage: 2}, "重擊")
	if got := s.of("m1"); *got != (Strike{Name: "重擊", TargetID: "p2", Damage: 2, Outcome: strikeHit}) {
		t.Fatalf("got %+v", got)
	}
}
