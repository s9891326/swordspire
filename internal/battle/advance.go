package battle

import (
	"log/slog"
	"maps"

	"github.com/s9891326/swordspire/internal/combat"
)

// 連續推進（WLD-12）停在整備點的原因。
const (
	StopDone    = "done"    // 推進滿指定關數
	StopBoss    = "boss"    // 打倒 BOSS
	StopTop     = "top"     // 已到本層最後一關
	StopLowHP   = "low_hp"  // 自動補給後仍有隊員 HP 過低
	StopTimeout = "timeout" // 有關卡超過立即結算上限
	StopWeapon  = "weapon"  // 有隊員的武器碎裂（CRF-10）

	StopWeaponLow = "weapon_low" // 有隊員的武器耐久低於警告比例（CRF-10）
	StopBossNext  = "boss_next"  // 下一關是 BOSS，由隊長決定是否開打
)

// push 是進行中的連續推進。
type push struct {
	stages  int  // 已通過的關數
	overran bool // 目前這一關超過立即結算上限
	// haul 是開始時各角色的本趟收穫，用來算出期間收穫；gained 累計各關的結算。
	haul   map[string]combat.Haul
	gained map[string]*Settlement
}

func (r *Room) newPush() *push {
	p := &push{haul: map[string]combat.Haul{}, gained: map[string]*Settlement{}}
	for _, id := range r.players {
		p.haul[id] = combat.Haul{Coins: r.haul[id].Coins, Items: maps.Clone(r.haul[id].Items)}
	}
	return p
}

// afterStage 在連續推進中過了一關、進入整備點後決定停下或直接開打下一關。
func (r *Room) afterStage(saved []*Settlement) {
	p := r.push
	if p == nil {
		return
	}
	p.stages++
	for i, id := range r.players {
		if saved[i] == nil {
			continue
		}
		if p.gained[id] == nil {
			p.gained[id] = &Settlement{Saved: true, Items: []ItemGain{}, Used: []ItemGain{}, Unlocked: []string{}}
		}
		p.gained[id].merge(*saved[i])
	}
	reason := r.stopReason(p)
	if reason == "" {
		cleared := r.floor
		r.floor = r.nextFloor()
		err := r.newStage()
		if err == nil {
			r.phase = PhaseFight
			return
		}
		// 內容在載入時已驗證，不應發生；停在整備點讓玩家回城。
		slog.Error("連續推進無法開始下一關", "floor", r.floor, "error", err)
		r.floor, reason = cleared, StopTop
	}
	r.push = nil
	for _, id := range r.players {
		before, now := p.haul[id], r.haul[id]
		items := maps.Clone(now.Items)
		for item, n := range before.Items {
			items[item] -= n
		}
		r.gained[id] = p.gained[id]
		r.summary[id] = &AdvanceSummary{Stages: p.stages, Reason: reason, Coins: now.Coins - before.Coins, Items: r.itemList(items)}
	}
}

// stopReason 回傳連續推進在剛通過的這一關停下的原因；空字串代表繼續。
func (r *Room) stopReason(p *push) string {
	if r.nextFloor() == 0 {
		return StopTop
	}
	if stage, _ := r.content.Rules.Tower.Stage(r.floor); stage.Boss {
		return StopBoss
	}
	for _, id := range r.players {
		if float64(r.carry[id].HP) < float64(r.maxHP(id))*r.content.Rules.AdvanceMinHP {
			return StopLowHP
		}
	}
	if len(r.broke) > 0 {
		return StopWeapon
	}
	for _, id := range r.players {
		if w := r.weaponView(id); w != nil && w.Low {
			return StopWeaponLow
		}
	}
	if next, ok := r.content.Rules.Tower.Stage(r.nextFloor()); ok && next.Boss {
		return StopBossNext
	}
	if p.overran {
		return StopTimeout
	}
	if p.stages >= r.content.Rules.AdvanceStages {
		return StopDone
	}
	return ""
}
