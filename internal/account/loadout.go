package account

import (
	"context"
	"fmt"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// Record 是角色累積的戰鬥紀錄（CHR-06）。
type Record struct {
	Clears       int `json:"clears"`        // 通過的關卡數
	Wipes        int `json:"wipes"`         // 全滅次數
	HighestFloor int `json:"highest_floor"` // 通過的最高關（全塔序號）；0 代表還沒通過任何一關
	Damage       int `json:"damage"`        // 造成的傷害
	Taken        int `json:"taken"`         // 承受的傷害
	Parries      int `json:"parries"`       // 招架成功次數
	Switches     int `json:"switches"`      // 切換接手次數
}

// Add 把 other 累加到 r；最高樓層取較大者。
func (r Record) Add(other Record) Record {
	return Record{
		Clears: r.Clears + other.Clears, Wipes: r.Wipes + other.Wipes,
		HighestFloor: max(r.HighestFloor, other.HighestFloor),
		Damage:       r.Damage + other.Damage, Taken: r.Taken + other.Taken,
		Parries: r.Parries + other.Parries, Switches: r.Switches + other.Switches,
	}
}

// SetLoadout 設定目前武器的劍技欄：自動戰鬥只使用其中的劍技，空清單代表只用普通攻擊。
// 劍技需屬於目前的武器、已解鎖、不重複且不超過欄位數。已開始的戰鬥不受影響。
func (s *Characters) SetLoadout(ctx context.Context, accountID int64, skillIDs []string) (Sheet, error) {
	c, err := s.store.UpdateCharacter(ctx, accountID, func(c *Character) error {
		slots := s.content.Character.SkillSlots
		if len(skillIDs) > slots {
			return &InputError{Message: fmt.Sprintf("劍技欄最多 %d 個", slots)}
		}
		w := s.content.Weapons[c.WeaponID]
		known := unlockedSkills(w, c.Proficiency[c.WeaponID])
		seen := map[string]bool{}
		for _, id := range skillIDs {
			switch {
			case !slices.Contains(w.SkillIDs, id):
				return &InputError{Message: "目前的武器沒有這個劍技"}
			case !slices.Contains(known, id):
				return &InputError{Message: "這個劍技尚未解鎖"}
			case seen[id]:
				return &InputError{Message: "劍技不能重複配置"}
			}
			seen[id] = true
		}
		if c.Loadouts == nil {
			c.Loadouts = map[string][]string{}
		}
		// 依武器的劍技清單順序保存。
		c.Loadouts[c.WeaponID] = slices.DeleteFunc(slices.Clone(w.SkillIDs), func(id string) bool { return !seen[id] })
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("配置劍技: %w", err)
	}
	return s.sheet(c)
}

// unlockedSkills 依武器清單順序回傳熟練度已解鎖的劍技。
func unlockedSkills(w content.Weapon, proficiency int) []string {
	var out []string
	for i, id := range w.SkillIDs {
		if proficiency >= w.UnlockAt[i] {
			out = append(out, id)
		}
	}
	return out
}

// equippedSkills 是出戰時使用的劍技：配置過就用配置（只保留仍可用的），否則取已解鎖的前幾招。
func (s *Characters) equippedSkills(c Character, w content.Weapon) []string {
	known := unlockedSkills(w, c.Proficiency[c.WeaponID])
	if chosen, ok := c.Loadouts[c.WeaponID]; ok {
		known = slices.DeleteFunc(known, func(id string) bool { return !slices.Contains(chosen, id) })
	}
	return known[:min(len(known), s.content.Character.SkillSlots)]
}
