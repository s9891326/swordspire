package battle

import (
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// StagePreview 是一關開打前可以公開的資訊（WLD-13）。
type StagePreview struct {
	Floor    int              `json:"floor"` // 全塔序號
	Boss     bool             `json:"boss"`
	Monsters []MonsterPreview `json:"monsters"` // 依進場順序，同種合併
}

// MonsterPreview 是一關裡的一種敵人。
type MonsterPreview struct {
	Name       string   `json:"name"`
	Count      int      `json:"count"`
	Weaknesses []string `json:"weaknesses"` // 弱點屬性：slash、pierce、blunt
	Drops      []string `json:"drops"`      // 可能掉落的道具名稱，含部位與最後一擊掉落
}

// PreviewStage 回傳第 floor 關（全塔序號，或 content.EventFloor）的資訊；沒有這一關時 ok 為 false。
func PreviewStage(c *content.Content, floor int) (StagePreview, bool) {
	stage, ok := stageAt(c, floor)
	if !ok {
		return StagePreview{}, false
	}
	out := StagePreview{Floor: floor, Boss: stage.Boss}
	index := map[string]int{} // 怪物 ID → 在 out.Monsters 的位置
	for _, id := range stage.MonsterIDs {
		if i, ok := index[id]; ok {
			out.Monsters[i].Count++
			continue
		}
		def := c.Monsters[id]
		m := MonsterPreview{Name: def.Name, Count: 1, Weaknesses: []string{}, Drops: []string{}}
		for _, w := range def.Weaknesses {
			m.Weaknesses = append(m.Weaknesses, string(w))
		}
		drops := slices.Clone(def.Drops)
		if floor == content.EventFloor {
			for _, stack := range c.Rules.EventBoss.FirstKill {
				drops = append(drops, content.Drop{ItemID: stack.ItemID, Chance: 1})
			}
		}
		for _, p := range def.Parts {
			drops = append(drops, p.Drops...)
		}
		if def.LastHitDrop != nil {
			drops = append(drops, *def.LastHitDrop)
		}
		for _, d := range drops {
			if name := c.Items[d.ItemID].Name; !slices.Contains(m.Drops, name) {
				m.Drops = append(m.Drops, name)
			}
		}
		index[id] = len(out.Monsters)
		out.Monsters = append(out.Monsters, m)
	}
	return out, true
}
