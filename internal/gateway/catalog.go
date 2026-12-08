package gateway

import (
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"slices"

	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
)

// catalog 是開戰前客戶端需要的選項。
type catalog struct {
	Weapons []weaponOption       `json:"weapons"`
	Styles  []battle.StyleOption `json:"styles"`
	TickMS  int64                `json:"tick_ms"` // 一個 tick 的毫秒數，供畫面倒數
	// RefillPercents 是自動補給可選的 HP 百分比門檻，不含「關閉」。
	RefillPercents []int `json:"refill_percents"`
	// Tower 讓畫面把全塔序號換算成「第幾層第幾關」，並列出可篩選的起始關。
	Tower towerOption `json:"tower"`
	// AdvanceStages 是整備點「連續推進」最多打的關數。
	AdvanceStages int `json:"advance_stages"`
	// StartStages 是所有可能當起始關的關卡資訊（各層的第 1、11、21……關），供出發畫面顯示。
	StartStages []battle.StagePreview `json:"start_stages"`
	// Event 是開放中的限時活動魔王；活動期間外省略，畫面不顯示入口。
	Event *battle.StagePreview `json:"event,omitempty"`
}

type towerOption struct {
	Layers         int `json:"layers"`
	StagesPerLayer int `json:"stages_per_layer"`
	BossEvery      int `json:"boss_every"`
	// LayerInfo 的第 i 項是第 i+1 層的名稱與說明。
	LayerInfo []layerOption `json:"layer_info"`
}

type layerOption struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// weaponOption 是建立角色畫面的一張武器卡片（UI-19）。
type weaponOption struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Speed 是普通攻擊速度：fast、medium 或 slow。
	Speed string `json:"speed"`
	// Defense 是成功率最高的自動防禦動作：parry、dodge 或 block。
	Defense    string `json:"defense"`
	FirstSkill string `json:"first_skill"`
}

// 普通攻擊前搖加硬直的 tick 數不超過這些值時，分別算快與中。
const (
	fastAttackTicks   = 6
	mediumAttackTicks = 10
)

func newWeaponOption(c *content.Content, w content.Weapon) weaponOption {
	o := weaponOption{ID: w.ID, Name: w.Name, Description: w.Description}
	switch ticks := w.BasicAttack.Windup + w.BasicAttack.Recovery; {
	case ticks <= fastAttackTicks:
		o.Speed = "fast"
	case ticks <= mediumAttackTicks:
		o.Speed = "medium"
	default:
		o.Speed = "slow"
	}
	// 同分時依招架、迴避、格擋的順序取前者。
	d := w.DefenseChance
	best := d.Parry
	o.Defense = "parry"
	if d.Dodge > best {
		o.Defense, best = "dodge", d.Dodge
	}
	if d.Block > best {
		o.Defense = "block"
	}
	if len(w.SkillIDs) > 0 {
		o.FirstSkill = c.Skills[w.SkillIDs[0]].Name
	}
	return o
}

// ServeCatalog 回傳可選的武器、戰報風格與 tick 長度。
func (g *Gateway) ServeCatalog(w http.ResponseWriter, _ *http.Request) {
	out := catalog{TickMS: g.opts.TickInterval.Milliseconds(), RefillPercents: g.content.Rules.RefillPercents}
	tower := g.content.Rules.Tower
	out.Tower = towerOption{Layers: len(tower.Layers), StagesPerLayer: tower.StagesPerLayer, BossEvery: tower.BossEvery, LayerInfo: []layerOption{}}
	for _, l := range tower.Layers {
		out.Tower.LayerInfo = append(out.Tower.LayerInfo, layerOption{Name: l.Name, Description: l.Description})
	}
	out.AdvanceStages = g.content.Rules.AdvanceStages
	all := slices.Repeat([]int{tower.StagesPerLayer}, len(tower.Layers))
	for _, floor := range tower.StartStages(all) {
		if p, ok := battle.PreviewStage(g.content, floor); ok {
			out.StartStages = append(out.StartStages, p)
		}
	}
	if g.eventOpen() {
		if p, ok := battle.PreviewStage(g.content, content.EventFloor); ok {
			out.Event = &p
		}
	}
	for _, id := range slices.Sorted(maps.Keys(g.content.Weapons)) {
		out.Weapons = append(out.Weapons, newWeaponOption(g.content, g.content.Weapons[id]))
	}
	for _, id := range g.content.StyleIDs() {
		out.Styles = append(out.Styles, battle.StyleOption{ID: id, Name: g.content.Styles[id].Name})
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(out); err != nil {
		slog.Debug("寫出開戰選項失敗", "error", err)
	}
}
