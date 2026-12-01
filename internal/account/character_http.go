package account

import (
	"maps"
	"net/http"
	"slices"
)

type newCharacter struct {
	Name   string `json:"name"`
	Weapon string `json:"weapon"`
}

type allocation struct {
	Strength int `json:"strength"`
	Agility  int `json:"agility"`
}

type characterBody struct {
	Name          string      `json:"name"`
	Weapon        namedBody   `json:"weapon"`
	Level         int         `json:"level"`
	Exp           int         `json:"exp"`
	ExpNext       int         `json:"exp_next"` // 0 代表已滿級
	UnspentPoints int         `json:"unspent_points"`
	HP            int         `json:"hp"`
	SP            int         `json:"sp"`
	Attack        int         `json:"attack"`
	Defense       int         `json:"defense"`
	Strength      int         `json:"strength"`
	Agility       int         `json:"agility"`
	Coins         int         `json:"coins"`
	Items         []itemBody  `json:"items"`
	Proficiency   int         `json:"proficiency"` // 目前武器的熟練度
	Skills        []skillBody `json:"skills"`      // 目前武器的所有劍技
}

type namedBody struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type itemBody struct {
	namedBody
	Quantity int `json:"quantity"`
}

type skillBody struct {
	namedBody
	UnlockAt int  `json:"unlock_at"`
	Unlocked bool `json:"unlocked"`
}

func (a *api) character(w http.ResponseWriter, r *http.Request) {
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
	writeJSON(w, http.StatusOK, a.opts.Characters.body(sheet))
}

func (a *api) createCharacter(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in newCharacter
	if !readJSON(w, r, &in, "內容必須是含 name 與 weapon 的 JSON 物件") {
		return
	}
	sheet, err := a.opts.Characters.Create(r.Context(), identity.Account.ID, in.Name, in.Weapon)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, a.opts.Characters.body(sheet))
}

func (a *api) allocate(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in allocation
	if !readJSON(w, r, &in, "內容必須是含整數 strength 或 agility 的 JSON 物件") {
		return
	}
	sheet, err := a.opts.Characters.Allocate(r.Context(), identity.Account.ID, in.Strength, in.Agility)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.opts.Characters.body(sheet))
}

// body 把角色轉成回應內容，附上顯示用的名稱。
func (s *Characters) body(sheet Sheet) characterBody {
	weapon := s.content.Weapons[sheet.WeaponID]
	out := characterBody{
		Name:   sheet.Name,
		Weapon: namedBody{ID: weapon.ID, Name: weapon.Name},
		Level:  sheet.Level, Exp: sheet.Exp, ExpNext: sheet.ExpNext, UnspentPoints: sheet.UnspentPoints,
		HP: sheet.Stats.HP, SP: sheet.Stats.SP, Attack: sheet.Stats.Attack, Defense: sheet.Stats.Defense,
		Strength: sheet.Stats.Strength, Agility: sheet.Stats.Agility,
		Coins:       sheet.Coins,
		Items:       []itemBody{},
		Proficiency: sheet.Proficiency[sheet.WeaponID],
		Skills:      []skillBody{},
	}
	for _, id := range slices.Sorted(maps.Keys(sheet.Items)) {
		name := id // 內容移除後仍顯示持有的道具
		if item, ok := s.content.Items[id]; ok {
			name = item.Name
		}
		out.Items = append(out.Items, itemBody{namedBody: namedBody{ID: id, Name: name}, Quantity: sheet.Items[id]})
	}
	for i, id := range weapon.SkillIDs {
		out.Skills = append(out.Skills, skillBody{
			namedBody: namedBody{ID: id, Name: s.content.Skills[id].Name},
			UnlockAt:  weapon.UnlockAt[i],
			Unlocked:  slices.Contains(sheet.SkillIDs, id),
		})
	}
	return out
}
