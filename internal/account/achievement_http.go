package account

import "net/http"

type achievementBody struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Title       string `json:"title"`
	Unlocked    bool   `json:"unlocked"`
	Progress    int    `json:"progress"`
	Count       int    `json:"count"`
}

type achievementsBody struct {
	Achievements []achievementBody `json:"achievements"`
	Selected     string            `json:"selected"` // 目前掛上稱號的成就 ID，空字串代表沒有
}

type titleRequest struct {
	AchievementID string `json:"achievement_id"`
}

func (a *api) achievements(w http.ResponseWriter, r *http.Request) {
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
	body := achievementsBody{Achievements: []achievementBody{}, Selected: sheet.Title}
	for _, v := range a.opts.Characters.Achievements(sheet) {
		body.Achievements = append(body.Achievements, achievementBody{
			ID: v.Achievement.ID, Name: v.Achievement.Name, Description: v.Achievement.Description,
			Title: v.Achievement.Title, Unlocked: v.Unlocked, Progress: v.Progress, Count: v.Achievement.Goal.Count,
		})
	}
	writeJSON(w, http.StatusOK, body)
}

func (a *api) setTitle(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in titleRequest
	if !readJSON(w, r, &in, "內容必須是含字串 achievement_id 的 JSON 物件") {
		return
	}
	sheet, err := a.opts.Characters.SetTitle(r.Context(), identity.Account.ID, in.AchievementID)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.opts.Characters.body(sheet))
}
