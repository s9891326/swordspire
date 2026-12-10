package account

import (
	"context"
	"fmt"

	"github.com/s9891326/swordspire/internal/content"
)

// AchievementView 是一項成就與角色目前的進度。
type AchievementView struct {
	Achievement content.Achievement
	Unlocked    bool
	Progress    int // 不超過目標數量
}

// Achievements 依內容中的順序列出成就與進度（WLD-08）。進度由累計紀錄推算，過去的紀錄也算數。
func (s *Characters) Achievements(sheet Sheet) []AchievementView {
	out := make([]AchievementView, len(s.content.Achievements))
	for i, a := range s.content.Achievements {
		out[i] = achievementView(a, sheet.Character)
	}
	return out
}

func achievementView(a content.Achievement, c Character) AchievementView {
	n := achievementProgress(a.Goal, c)
	return AchievementView{Achievement: a, Unlocked: n >= a.Goal.Count, Progress: min(a.Goal.Count, n)}
}

func achievementProgress(g content.Goal, c Character) int {
	switch g.Type {
	case content.GoalLevel:
		return c.Level
	case content.GoalClears:
		return c.Record.Clears
	case content.GoalParries:
		return c.Record.Parries
	case content.GoalSwitches:
		return c.Record.Switches
	}
	return progress(g, c)
}

// SetTitle 掛上成就 id 的稱號；空字串代表取下。只能掛已解鎖的。稱號不影響能力值。
func (s *Characters) SetTitle(ctx context.Context, accountID int64, id string) (Sheet, error) {
	a, ok := s.content.Achievement(id)
	if id != "" && !ok {
		return Sheet{}, &InputError{Message: "沒有這個稱號"}
	}
	c, err := s.store.UpdateCharacter(ctx, accountID, func(c *Character) error {
		if id != "" && !achievementView(a, *c).Unlocked {
			return &InputError{Message: "這個稱號尚未解鎖"}
		}
		c.Title = id
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("設定稱號: %w", err)
	}
	return s.sheet(c)
}
