package battle

import (
	"maps"
	"math"
	"slices"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// stageEvent 在進入整備點時依機率抽一個關卡間事件並套用到全隊（WLD-04），
// 回傳供戰報使用的事件。寶箱的內容進入本趟收穫，泉水與陷阱改變帶到下一關的 HP / SP。
// 只由房間 goroutine 呼叫，亂數依角色順序取用。
func (r *Room) stageEvent() []combat.Event {
	clear(r.found)
	def, ok := r.rollStageEvent()
	if !ok {
		return nil
	}
	stage, _ := r.content.Rules.Tower.Stage(r.floor) // 剛通過的關
	for i, id := range r.players {
		got := &StageEvent{Name: def.Name, Kind: string(def.Kind), Line: def.Line, Items: []ItemGain{}}
		base := r.base[i]
		v := r.carry[id]
		before := v
		switch def.Kind {
		case content.EventChest:
			span := def.CoinsMax - def.CoinsMin + 1
			reward := combat.Reward{Coins: int(math.Round(float64(def.CoinsMin+int(r.rng.Float64()*float64(span))) * stage.RewardScale))}
			reward.AddItems(combat.RollDrops(def.Drops, r.dropRate[id], r.rng))
			r.haul[id].Add(reward)
			got.Coins, got.Items = reward.Coins, r.itemList(reward.Items)
		case content.EventSpring:
			v.HP = min(base.MaxHP, v.HP+share(base.MaxHP, def.HPRatio))
			v.SP = min(base.MaxSP, v.SP+share(base.MaxSP, def.SPRatio))
		case content.EventTrap:
			v.HP = max(1, v.HP-share(base.MaxHP, def.HPRatio))
		}
		r.carry[id] = v
		got.HP, got.SP = v.HP-before.HP, v.SP-before.SP
		r.found[id] = got
	}
	e := combat.Event{Kind: combat.EventStage, Tick: r.clock, StageEventID: def.ID}
	r.events = append(r.events, e)
	return []combat.Event{e}
}

// rollStageEvent 先擲是否觸發，再依權重抽一個事件。沒有事件內容或機率為 0 時不取亂數。
func (r *Room) rollStageEvent() (content.StageEvent, bool) {
	chance := r.content.Rules.StageEventChance
	if chance <= 0 || len(r.content.Events) == 0 || r.rng.Float64() >= chance {
		return content.StageEvent{}, false
	}
	ids := slices.Sorted(maps.Keys(r.content.Events))
	total := 0
	for _, id := range ids {
		total += r.content.Events[id].Weight
	}
	pick := int(r.rng.Float64() * float64(total))
	for _, id := range ids {
		if pick -= r.content.Events[id].Weight; pick < 0 {
			return r.content.Events[id], true
		}
	}
	return r.content.Events[ids[len(ids)-1]], true
}

// share 是上限的 ratio 倍，四捨五入。
func share(limit int, ratio float64) int { return int(math.Round(float64(limit) * ratio)) }
