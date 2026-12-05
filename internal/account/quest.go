package account

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/s9891326/swordspire/internal/content"
)

// Character.Counters 的鍵前綴。
const (
	counterKill  = "kill:"
	counterCraft = "craft:"
	counterEvent = "event:"
)

// count 累加一項任務進度用的次數。
func (c *Character) count(key string, n int) {
	if c.Counters == nil {
		c.Counters = map[string]int{}
	}
	c.Counters[key] += n
}

// QuestState 是任務對角色的狀態。
type QuestState string

// 任務狀態。
const (
	QuestLocked QuestState = "locked" // 前置任務還沒領獎
	QuestActive QuestState = "active" // 進行中
	QuestReady  QuestState = "ready"  // 目標達成，可以領獎
	QuestDone   QuestState = "done"   // 已領獎
)

// QuestView 是一個任務與角色目前的進度。
type QuestView struct {
	Quest    content.Quest
	State    QuestState
	Progress int // 不超過目標數量
}

// Quests 依內容中的順序列出任務與進度。接任務前累積的擊倒、製作與樓層紀錄也算數。
func (s *Characters) Quests(sheet Sheet) []QuestView {
	out := make([]QuestView, len(s.content.Quests))
	for i, q := range s.content.Quests {
		out[i] = questView(q, sheet.Character)
	}
	return out
}

func questView(q content.Quest, c Character) QuestView {
	v := QuestView{Quest: q, State: QuestActive, Progress: min(q.Goal.Count, progress(q.Goal, c))}
	switch {
	case c.Quests[q.ID]:
		v.State, v.Progress = QuestDone, q.Goal.Count
	case slices.ContainsFunc(q.Requires, func(id string) bool { return !c.Quests[id] }):
		v.State = QuestLocked
	case v.Progress >= q.Goal.Count:
		v.State = QuestReady
	}
	return v
}

// progress 是角色目前達成目標的數量。
func progress(g content.Goal, c Character) int {
	switch g.Type {
	case content.GoalKill:
		return counted(c, counterKill, g.Target)
	case content.GoalCraft:
		return counted(c, counterCraft, g.Target)
	case content.GoalFloor:
		return c.Record.HighestFloor
	case content.GoalAllocate:
		return c.StrengthPoints + c.AgilityPoints + c.VitalityPoints + c.SpiritPoints + c.LuckPoints
	case content.GoalDeliver:
		return c.Items[g.Target]
	}
	return 0
}

// counted 回傳 target 的次數；target 為空時加總所有目標。
func counted(c Character, prefix, target string) int {
	if target != "" {
		return c.Counters[prefix+target]
	}
	total := 0
	for key, n := range c.Counters {
		if strings.HasPrefix(key, prefix) {
			total += n
		}
	}
	return total
}

// ClaimQuest 領取任務獎勵：檢查目標、扣除繳交的素材、發放獎勵，全在同一個 transaction 內。
// 已領過的任務不再發放，直接回傳目前的角色，因此重送是安全的。
func (s *Characters) ClaimQuest(ctx context.Context, accountID int64, questID string) (Sheet, error) {
	q, ok := s.content.Quest(questID)
	if !ok {
		return Sheet{}, &InputError{Message: "沒有這個任務"}
	}
	c, err := s.store.UpdateCharacter(ctx, accountID, func(c *Character) error {
		switch questView(q, *c).State {
		case QuestDone:
			return nil
		case QuestLocked:
			return &InputError{Message: "要先完成前置任務"}
		case QuestActive:
			return &InputError{Message: "任務目標尚未達成"}
		}
		if q.Goal.Type == content.GoalDeliver {
			c.Items[q.Goal.Target] -= q.Goal.Count
		}
		gain := Gain{WeaponID: c.WeaponID, Exp: q.Reward.Exp, Coins: q.Reward.Coins, Items: map[string]int{}}
		for _, stack := range q.Reward.Items {
			gain.Items[stack.ItemID] += stack.Quantity
		}
		s.apply(c, gain)
		if c.Quests == nil {
			c.Quests = map[string]bool{}
		}
		c.Quests[q.ID] = true
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("領取任務獎勵: %w", err)
	}
	return s.sheet(c)
}
