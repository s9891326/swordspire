package account

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/s9891326/swordspire/internal/content"
)

// Roller 回傳 0 到 n-1 的隨機整數；製作的品質只在伺服器以它抽出。
type Roller func(n int) int

// WithRoller 換掉製作用的亂數來源（測試用），回傳 s 本身。預設是 math/rand/v2。
func (s *Characters) WithRoller(r Roller) *Characters {
	s.roll = r
	return s
}

func (s *Characters) rollN(n int) int {
	if s.roll != nil {
		return s.roll(n)
	}
	return rand.IntN(n)
}

// RecipeView 是一條配方與角色目前的製作條件。
type RecipeView struct {
	Recipe content.Recipe
	// Owned 依 Recipe.Materials 的順序列出角色持有的素材數量。
	Owned []int
	// Floor 是角色目前的品質下限，沒有品質的配方為 0；上限是 Recipe.Quality.Max。
	Floor int
	// CanCraft 表示素材與晶幣足夠製作一次。
	CanCraft bool
}

// Recipes 依配方 ID 排序列出所有配方，附上角色的持有量與目前的品質範圍。
func (s *Characters) Recipes(sheet Sheet) []RecipeView {
	var out []RecipeView
	for _, r := range s.content.Recipes {
		v := RecipeView{Recipe: r, CanCraft: sheet.Coins >= r.Coins}
		for _, m := range r.Materials {
			n := sheet.Items[m.ItemID]
			v.Owned = append(v.Owned, n)
			v.CanCraft = v.CanCraft && n >= m.Quantity
		}
		if r.Quality != nil {
			v.Floor = s.content.Character.Forging.Floor(*r.Quality, sheet.Forging)
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b RecipeView) int { return strings.Compare(a.Recipe.ID, b.Recipe.ID) })
	return out
}

// Craft 依配方製作 quantity 次：扣素材與晶幣、產出成品、增加鍛造熟練度，全在同一個 transaction 內。
// 裝備每件各自抽品質，抽完才累積熟練度，所以同一批的下限相同。
// 同一個 requestID 只會執行一次，重送回傳目前的角色。
func (s *Characters) Craft(ctx context.Context, accountID int64, requestID, recipeID string, quantity int) (Sheet, error) {
	if err := checkTrade(requestID, quantity); err != nil {
		return Sheet{}, err
	}
	r, ok := s.content.Recipes[recipeID]
	if !ok {
		return Sheet{}, &InputError{Message: "沒有這個配方"}
	}
	item := s.content.Items[r.ItemID]
	c, err := s.store.UpdateCharacterOnce(ctx, accountID, requestID, func(c *Character) error {
		if cost := r.Coins * quantity; c.Coins < cost {
			return &InputError{Message: "晶幣不足"}
		}
		for _, m := range r.Materials {
			if c.Items[m.ItemID] < m.Quantity*quantity {
				return &InputError{Message: fmt.Sprintf("%s不足", s.content.Items[m.ItemID].Name)}
			}
		}
		c.Coins -= r.Coins * quantity
		c.count(counterCraft+r.ID, quantity)
		for _, m := range r.Materials {
			c.Items[m.ItemID] -= m.Quantity * quantity
		}
		if item.Equipment == nil {
			if c.Items == nil {
				c.Items = map[string]int{}
			}
			c.Items[r.ItemID] += r.Quantity * quantity
			return nil
		}
		floor := s.content.Character.Forging.Floor(*r.Quality, c.Forging)
		for range quantity {
			quality := floor + s.rollN(r.Quality.Max-floor+1)
			c.Equipment = append(c.Equipment, newEquipmentAt(r.ItemID, *item.Equipment, quality))
		}
		c.Forging += s.content.Character.Forging.Gain * quantity
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("製作道具: %w", err)
	}
	return s.sheet(c)
}
