package account

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// EnhanceResult 是一次強化的結果；重送同一個請求時不會再有結果。
type EnhanceResult struct {
	Success bool
	// Rate 是這次嘗試的成功率（0～1）。
	Rate float64
	// Level 是強化後的等級。
	Level int
}

// Enhance 強化武器 equipmentID 一次：選 direction 方向，額外加入 boosters 個輔助素材提高成功率。
// 成功升 1 級並套用該方向的加成；失敗降 1 級並還原最近一級的加成，裝備不會損毀。
// 晶幣與素材不論成敗都會扣除。同一個 requestID 只會執行一次，重送回傳目前的角色與 nil 結果。
func (s *Characters) Enhance(ctx context.Context, accountID int64, requestID string, equipmentID int64, direction string, boosters int) (Sheet, *EnhanceResult, error) {
	if err := checkTrade(requestID, 1); err != nil {
		return Sheet{}, nil, err
	}
	rules := s.content.Character.Enhance
	dir, ok := rules.Direction(direction)
	switch {
	case rules.MaxLevel() == 0:
		return Sheet{}, nil, &InputError{Message: "目前不能強化"}
	case !ok:
		return Sheet{}, nil, &InputError{Message: "沒有這個強化方向"}
	case boosters < 0 || boosters > rules.Boost.MaxItems:
		return Sheet{}, nil, &InputError{Message: fmt.Sprintf("輔助素材需為 0～%d 個", rules.Boost.MaxItems)}
	}
	var result *EnhanceResult
	c, err := s.store.UpdateCharacterOnce(ctx, accountID, requestID, func(c *Character) error {
		i := slices.IndexFunc(c.Equipment, func(e Equipment) bool { return e.ID == equipmentID })
		if i < 0 {
			return &InputError{Message: "沒有這件裝備"}
		}
		e := &c.Equipment[i]
		def := s.content.Items[e.ItemID].Equipment
		if def == nil || def.Slot != content.SlotMainHand {
			return &InputError{Message: "只有武器可以強化"}
		}
		if e.Enhance >= rules.MaxLevel() {
			return &InputError{Message: fmt.Sprintf("已達最高強化等級 +%d", rules.MaxLevel())}
		}
		cost := rules.Levels[e.Enhance].Coins
		if c.Coins < cost {
			return &InputError{Message: "晶幣不足"}
		}
		if boosters > 0 && c.itemLocked(rules.Boost.ItemID) {
			return errLocked(s.content.Items[rules.Boost.ItemID].Name)
		}
		if boosters > 0 && c.Items[rules.Boost.ItemID] < boosters {
			return &InputError{Message: fmt.Sprintf("%s不足", s.content.Items[rules.Boost.ItemID].Name)}
		}
		c.Coins -= cost
		if boosters > 0 {
			c.Items[rules.Boost.ItemID] -= boosters
		}
		rate := rules.SuccessRate(e.Enhance, dir, boosters)
		// 以 0～9999 的整數抽，小於 成功率 × 10000 就成功，避免浮點誤差。
		ok := float64(s.rollN(10000)) < rate*10000
		if ok {
			e.EnhanceSteps = append(e.EnhanceSteps, dir.ID)
			applyStep(e, dir, 1, def.Durability)
		} else if n := len(e.EnhanceSteps); n > 0 {
			last := e.EnhanceSteps[n-1]
			e.EnhanceSteps = e.EnhanceSteps[:n-1]
			if prev, known := rules.Direction(last); known {
				applyStep(e, prev, -1, def.Durability)
			}
		}
		e.Enhance = len(e.EnhanceSteps)
		result = &EnhanceResult{Success: ok, Rate: rate, Level: e.Enhance}
		return nil
	})
	if err != nil {
		return Sheet{}, nil, fmt.Errorf("強化武器: %w", err)
	}
	sheet, err := s.sheet(c)
	return sheet, result, err
}

// applyStep 把一級強化的加成加到裝備上（sign 為 1），或還原（sign 為 -1）。
func applyStep(e *Equipment, d content.EnhanceDirection, sign, baseDurability int) {
	e.Attack = max(0, e.Attack+sign*d.Attack)
	e.Defense = max(0, e.Defense+sign*d.Defense)
	e.Strength = max(0, e.Strength+sign*d.Strength)
	e.Agility = max(0, e.Agility+sign*d.Agility)
	if d.DurabilityPct > 0 && e.MaxDurability > 0 {
		// 堅韌：耐久上限與目前耐久各增加道具基礎上限的一定比例（CRF-10）；還原時目前耐久最少剩 1。
		n := max(1, int(math.Round(float64(baseDurability*d.DurabilityPct)/100)))
		if sign > 0 {
			e.MaxDurability += n
			e.Durability += n
		} else {
			e.MaxDurability = max(1, e.MaxDurability-n)
			e.Durability = min(e.MaxDurability, max(1, e.Durability-n))
		}
	}
}
