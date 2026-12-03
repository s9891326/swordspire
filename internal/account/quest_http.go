package account

import (
	"net/http"

	"github.com/s9891326/swordspire/internal/content"
)

type questBody struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Category    content.QuestCategory `json:"category"`
	Description string                `json:"description"`
	State       QuestState            `json:"state"`
	Goal        questGoalBody         `json:"goal"`
	Reward      questRewardBody       `json:"reward"`
}

type questGoalBody struct {
	Type     content.GoalType `json:"type"`
	Target   string           `json:"target"` // 目標的顯示名稱，不限目標時為空
	Count    int              `json:"count"`
	Progress int              `json:"progress"`
}

type questRewardBody struct {
	Exp   int         `json:"exp"`
	Coins int         `json:"coins"`
	Items []stackBody `json:"items"`
}

type questsBody struct {
	Quests []questBody `json:"quests"`
}

type claimRequest struct {
	QuestID string `json:"quest_id"`
}

func (a *api) quests(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	sheet, err := a.opts.Characters.Get(r.Context(), identity.Account.ID)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.opts.Characters.questsBody(sheet))
}

func (s *Characters) questsBody(sheet Sheet) questsBody {
	out := questsBody{Quests: []questBody{}}
	for _, v := range s.Quests(sheet) {
		q := v.Quest
		body := questBody{
			ID: q.ID, Name: q.Name, Category: q.Category, Description: q.Description, State: v.State,
			Goal:   questGoalBody{Type: q.Goal.Type, Target: s.targetName(q.Goal), Count: q.Goal.Count, Progress: v.Progress},
			Reward: questRewardBody{Exp: q.Reward.Exp, Coins: q.Reward.Coins, Items: []stackBody{}},
		}
		for _, stack := range q.Reward.Items {
			body.Reward.Items = append(body.Reward.Items, stackBody{
				Item: namedBody{ID: stack.ItemID, Name: s.content.Items[stack.ItemID].Name}, Quantity: stack.Quantity,
			})
		}
		out.Quests = append(out.Quests, body)
	}
	return out
}

// targetName 是任務目標的顯示名稱；配方以產物命名。
func (s *Characters) targetName(g content.Goal) string {
	switch g.Type {
	case content.GoalKill:
		return s.content.Monsters[g.Target].Name
	case content.GoalCraft:
		return s.content.Items[s.content.Recipes[g.Target].ItemID].Name
	case content.GoalDeliver:
		return s.content.Items[g.Target].Name
	}
	return ""
}

func (a *api) claimQuest(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in claimRequest
	if !readJSON(w, r, &in, "內容必須是含字串 quest_id 的 JSON 物件") {
		return
	}
	sheet, err := a.opts.Characters.ClaimQuest(r.Context(), identity.Account.ID, in.QuestID)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.opts.Characters.body(sheet))
}
