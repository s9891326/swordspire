package account

import (
	"context"
	"errors"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func TestAchievementProgress(t *testing.T) {
	c := Character{
		Level:    7,
		Counters: map[string]int{"kill:gray_wolf": 3, "kill:fang_king": 1, "craft:craft_iron_sword": 2},
		Record:   Record{HighestFloor: 12, Clears: 40, Parries: 5, Switches: 6},
	}
	tests := []struct {
		name string
		goal content.Goal
		want int
		done bool
	}{
		{"任何怪物", content.Goal{Type: content.GoalKill, Count: 4}, 4, true},
		{"指定怪物不足", content.Goal{Type: content.GoalKill, Target: "gray_wolf", Count: 4}, 3, false},
		{"製作", content.Goal{Type: content.GoalCraft, Count: 5}, 2, false},
		{"關卡剛好達成", content.Goal{Type: content.GoalFloor, Count: 12}, 12, true},
		{"超過目標時進度封頂", content.Goal{Type: content.GoalFloor, Count: 10}, 10, true},
		{"等級", content.Goal{Type: content.GoalLevel, Count: 8}, 7, false},
		{"過關數", content.Goal{Type: content.GoalClears, Count: 40}, 40, true},
		{"招架", content.Goal{Type: content.GoalParries, Count: 100}, 5, false},
		{"切換", content.Goal{Type: content.GoalSwitches, Count: 6}, 6, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := achievementView(content.Achievement{Goal: tt.goal}, c)
			if got.Progress != tt.want || got.Unlocked != tt.done {
				t.Errorf("進度 = %d、解鎖 = %v，want %d、%v", got.Progress, got.Unlocked, tt.want, tt.done)
			}
		})
	}
}

// 只能掛已解鎖的稱號，可以取下，能力值不受影響。
func TestSetTitle(t *testing.T) {
	ctx := context.Background()
	characters, store, _ := newCharacters(t)
	before, err := characters.Create(ctx, 1, "艾琳", "rapier")
	if err != nil {
		t.Fatal(err)
	}
	var input *InputError
	for _, id := range []string{"first_blood", "no_such_title"} {
		if _, err := characters.SetTitle(ctx, 1, id); !errors.As(err, &input) {
			t.Errorf("SetTitle(%q) = %v，want InputError", id, err)
		}
	}

	c := store[1]
	c.Counters = map[string]int{"kill:gray_wolf": 1}
	store[1] = c
	sheet, err := characters.SetTitle(ctx, 1, "first_blood")
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Title != "first_blood" || characters.body(sheet).Title != "見習劍士" {
		t.Errorf("稱號 = %q（%q）", sheet.Title, characters.body(sheet).Title)
	}
	if sheet.Stats != before.Stats {
		t.Errorf("掛稱號後能力值改變：%+v → %+v", before.Stats, sheet.Stats)
	}
	if sheet, err = characters.SetTitle(ctx, 1, ""); err != nil || sheet.Title != "" {
		t.Errorf("取下稱號 = %q, %v", sheet.Title, err)
	}
}
