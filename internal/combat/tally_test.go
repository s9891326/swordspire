package combat

import (
	"maps"
	"testing"
)

func TestTallies(t *testing.T) {
	tests := []struct {
		name   string
		events []Event
		want   map[string]Tally
	}{
		{"沒有事件", nil, map[string]Tally{}},
		{"命中同時記傷害與承傷", []Event{
			{Kind: EventHit, ActorID: "a", TargetID: "m", Damage: 30},
			{Kind: EventHit, ActorID: "m", TargetID: "a", Damage: 7},
		}, map[string]Tally{"a": {Damage: 30, Taken: 7}, "m": {Damage: 7, Taken: 30}}},
		{"狀態傷害歸給施加者", []Event{
			{Kind: EventStatusDamage, ActorID: "m", TargetID: "a", Damage: 4},
		}, map[string]Tally{"a": {Damage: 4}, "m": {Taken: 4}}},
		{"招架記在防守方", []Event{
			{Kind: EventParried, ActorID: "m", TargetID: "a"},
			{Kind: EventParried, ActorID: "m", TargetID: "a"},
		}, map[string]Tally{"a": {Parries: 2}}},
		{"同一次接手多位招架者只算一次", []Event{
			{Tick: 5, Kind: EventSwitched, ActorID: "a", TargetID: "b"},
			{Tick: 5, Kind: EventSwitched, ActorID: "a", TargetID: "c"},
			{Tick: 6, Kind: EventSwitched, ActorID: "a", TargetID: "b"},
		}, map[string]Tally{"a": {Switches: 2}}},
		{"其他事件不計", []Event{{Kind: EventDodged, ActorID: "m", TargetID: "a"}}, map[string]Tally{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Tallies(tt.events); !maps.Equal(got, tt.want) {
				t.Errorf("Tallies() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
