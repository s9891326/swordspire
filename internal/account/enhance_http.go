package account

import (
	"net/http"
)

type enhanceRequest struct {
	RequestID   string `json:"request_id"`
	EquipmentID int64  `json:"equipment_id"`
	Direction   string `json:"direction"`
	Boosters    int    `json:"boosters"` // 額外加入的輔助素材數量，省略為 0
}

type directionBody struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Attack         int     `json:"attack"`
	Defense        int     `json:"defense"`
	Strength       int     `json:"strength"`
	Agility        int     `json:"agility"`
	Durability     int     `json:"durability"`
	SuccessPenalty float64 `json:"success_penalty"`
}

type enhanceLevelBody struct {
	Level   int     `json:"level"` // 強化後的等級
	Success float64 `json:"success"`
	Coins   int     `json:"coins"`
}

type boostBody struct {
	Item     namedBody `json:"item"`
	PerItem  float64   `json:"per_item"`
	MaxItems int       `json:"max_items"`
	Owned    int       `json:"owned"`
}

type enhanceRulesBody struct {
	MaxLevel   int                `json:"max_level"`
	Levels     []enhanceLevelBody `json:"levels"`
	Boost      boostBody          `json:"boost"`
	Directions []directionBody    `json:"directions"`
}

type enhanceResultBody struct {
	Success bool    `json:"success"`
	Rate    float64 `json:"rate"`
	Level   int     `json:"level"`
}

// enhanceResponse 是強化後的角色；重送同一個請求時沒有 result。
type enhanceResponse struct {
	characterBody
	Result *enhanceResultBody `json:"result,omitempty"`
}

func (a *api) enhanceRules(w http.ResponseWriter, r *http.Request) {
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
	writeJSON(w, http.StatusOK, a.opts.Characters.enhanceRulesBody(sheet))
}

func (s *Characters) enhanceRulesBody(sheet Sheet) enhanceRulesBody {
	rules := s.content.Character.Enhance
	out := enhanceRulesBody{MaxLevel: rules.MaxLevel(), Levels: []enhanceLevelBody{}, Directions: []directionBody{}}
	for i, l := range rules.Levels {
		out.Levels = append(out.Levels, enhanceLevelBody{Level: i + 1, Success: l.Success, Coins: l.Coins})
	}
	if rules.Boost.ItemID != "" {
		out.Boost = boostBody{
			Item:    namedBody{ID: rules.Boost.ItemID, Name: s.content.Items[rules.Boost.ItemID].Name},
			PerItem: rules.Boost.PerItem, MaxItems: rules.Boost.MaxItems, Owned: sheet.Items[rules.Boost.ItemID],
		}
	}
	for _, d := range rules.Directions {
		out.Directions = append(out.Directions, directionBody{
			ID: d.ID, Name: d.Name, Attack: d.Attack, Defense: d.Defense, Strength: d.Strength,
			Agility: d.Agility, Durability: d.Durability, SuccessPenalty: d.SuccessPenalty,
		})
	}
	return out
}

func (a *api) enhance(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in enhanceRequest
	if !readJSON(w, r, &in, "內容必須是含 request_id、整數 equipment_id 與 direction 的 JSON 物件") {
		return
	}
	sheet, result, err := a.opts.Characters.Enhance(r.Context(), identity.Account.ID, in.RequestID, in.EquipmentID, in.Direction, in.Boosters)
	if err != nil {
		writeFailure(w, err)
		return
	}
	out := enhanceResponse{characterBody: a.opts.Characters.body(sheet)}
	if result != nil {
		out.Result = &enhanceResultBody{Success: result.Success, Rate: result.Rate, Level: result.Level}
	}
	writeJSON(w, http.StatusOK, out)
}
