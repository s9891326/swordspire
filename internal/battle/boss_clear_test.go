package battle

import (
	"context"
	"math/rand/v2"
	"slices"
	"testing"
)

// 通過 BOSS 關時回報關卡與全隊，一般關不回報（WLD-08）。
func TestBossClearReport(t *testing.T) {
	c := projectContent(t)
	tests := []struct {
		name  string
		floor int
		want  []int
	}{
		{"BOSS 關", 10, []int{10}},
		{"一般關", 9, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var floors []int
			var names []string
			room, err := New(c, []Hero{strongHero(c, nil)}, rand.New(rand.NewPCG(3, 1)), WithFloor(tt.floor),
				WithBossClear(func(_ context.Context, floor int, members []RunMember) {
					floors = append(floors, floor)
					for _, m := range members {
						names = append(names, m.Name)
					}
				}))
			if err != nil {
				t.Fatal(err)
			}
			r, ticks := run(t, room)
			playOut(t, r, ticks)
			if !slices.Equal(floors, tt.want) {
				t.Errorf("回報的關 = %v，want %v", floors, tt.want)
			}
			if len(names) != len(tt.want) {
				t.Errorf("回報的隊員 = %v", names)
			}
		})
	}
}
