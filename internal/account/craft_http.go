package account

import (
	"net/http"

	"github.com/s9891326/swordspire/internal/content"
)

type craftRequest struct {
	RequestID string `json:"request_id"`
	RecipeID  string `json:"recipe_id"`
	Quantity  int    `json:"quantity"` // 省略時為 1
	Name      string `json:"name"`     // 命名鑄劍的名字，只用於武器配方
}

// craftResponse 是製作後的角色；forged_id 是這個請求鑄出的武器。
type craftResponse struct {
	characterBody
	ForgedID int64 `json:"forged_id,omitempty"`
}

type materialBody struct {
	Item     namedBody `json:"item"`
	Quantity int       `json:"quantity"` // 每次製作需要的數量
	Owned    int       `json:"owned"`
}

// qualityBody 是成品品質（百分比）的實際範圍：min 已含鍛造熟練度的加成，base_min 是配方原本的下限。
type qualityBody struct {
	Min     int `json:"min"`
	Max     int `json:"max"`
	BaseMin int `json:"base_min"`
}

type recipeBody struct {
	ID       string            `json:"id"`
	Item     namedBody         `json:"item"` // 產物
	Kind     content.ItemKind  `json:"kind"`
	Slot     content.EquipSlot `json:"slot,omitempty"` // 裝備部位
	Rarity   content.Rarity    `json:"rarity"`
	Quantity int               `json:"quantity"` // 每次製作的產出數量
	Coins    int               `json:"coins"`
	Material []materialBody    `json:"materials"`
	Quality  *qualityBody      `json:"quality,omitempty"` // 只有防具與飾品有品質
	Named    bool              `json:"named"`             // 主手武器：製作時要取名
	CanCraft bool              `json:"can_craft"`
	Stats    []string          `json:"stats,omitempty"` // 產物的基礎屬性說明
}

// namingBody 是命名鑄劍的規則。
type namingBody struct {
	MaxLength  int `json:"max_length"`
	MinPercent int `json:"min_percent"`
	MaxPercent int `json:"max_percent"`
}

type recipesBody struct {
	Forging int          `json:"forging"` // 角色的鍛造熟練度
	Naming  namingBody   `json:"naming"`
	Recipes []recipeBody `json:"recipes"`
}

func (a *api) recipes(w http.ResponseWriter, r *http.Request) {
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
	writeJSON(w, http.StatusOK, a.opts.Characters.recipesBody(sheet))
}

func (s *Characters) recipesBody(sheet Sheet) recipesBody {
	n := s.content.Character.Forging.Naming
	out := recipesBody{Forging: sheet.Forging, Recipes: []recipeBody{},
		Naming: namingBody{MaxLength: n.MaxLength, MinPercent: n.Percent.Min, MaxPercent: n.Percent.Max}}
	for _, v := range s.Recipes(sheet) {
		r := v.Recipe
		item := s.content.Items[r.ItemID]
		body := recipeBody{
			ID: r.ID, Item: namedBody{ID: item.ID, Name: item.Name}, Kind: item.Kind, Rarity: item.Rarity,
			Quantity: r.Quantity, Coins: r.Coins, Material: []materialBody{}, Named: r.Named, CanCraft: v.CanCraft,
			Stats: s.itemStats(item.ID),
		}
		if body.Rarity == "" {
			body.Rarity = content.RarityCommon
		}
		if item.Equipment != nil {
			body.Slot = item.Equipment.Slot
		}
		if r.Quality != nil {
			body.Quality = &qualityBody{Min: v.Floor, Max: r.Quality.Max, BaseMin: r.Quality.Min}
		}
		for i, m := range r.Materials {
			body.Material = append(body.Material, materialBody{
				Item:     namedBody{ID: m.ItemID, Name: s.content.Items[m.ItemID].Name},
				Quantity: m.Quantity, Owned: v.Owned[i],
			})
		}
		out.Recipes = append(out.Recipes, body)
	}
	return out
}

func (a *api) craft(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in craftRequest
	if !readJSON(w, r, &in, "內容必須是含 request_id 與 recipe_id 的 JSON 物件") {
		return
	}
	if in.Quantity == 0 {
		in.Quantity = 1
	}
	order := CraftOrder(in)
	sheet, forged, err := a.opts.Characters.Craft(r.Context(), identity.Account.ID, order)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, craftResponse{characterBody: a.opts.Characters.body(sheet), ForgedID: forged})
}
