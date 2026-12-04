package battle

import (
	"context"
	"maps"
	"slices"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// Drink 讓角色在整備點對自己喝一瓶回復藥水（WLD-10），沒有前搖與冷卻。
// have 是送出指令時看到的剩餘數量：與房間不符時回傳 ErrPotionChanged，重送的指令不會多喝。
// 不在整備點回傳 ErrNotResting，HP 已滿回傳 ErrFullHP，沒有藥水回傳 ErrNoPotion。
// 喝掉的藥水在下一次結算扣除。
func (r *Room) Drink(ctx context.Context, player string, have int) error {
	var err error
	if callErr := r.call(ctx, func() {
		switch {
		case !slices.Contains(r.players, player):
			err = ErrNoPlayer
		case r.phase != PhaseRest:
			err = ErrNotResting
		case r.potions(player) == 0:
			err = ErrNoPotion
		case r.potions(player) != have:
			err = ErrPotionChanged
		case r.carry[player].HP >= r.maxHP(player):
			err = ErrFullHP
		default:
			events := []combat.Event{r.drink(player)}
			r.publish(events, true)
			for s := range r.subs {
				// 剛進整備點時 publish 已送過整備點訊息。
				if s.player == player && r.restFor > 0 {
					r.sendRest(s)
				}
			}
		}
	}); callErr != nil {
		return callErr
	}
	return err
}

// SetRefill 改變角色的自動補給門檻（HP 百分比，0 是關閉），下次進整備點起生效。
func (r *Room) SetRefill(ctx context.Context, player string, percent int) error {
	var err error
	if callErr := r.call(ctx, func() {
		switch {
		case !r.validRefill(percent):
			err = ErrBadRefill
		case !slices.Contains(r.players, player):
			err = ErrNoPlayer
		default:
			r.refill[player] = percent
		}
	}); callErr != nil {
		return callErr
	}
	return err
}

func (r *Room) validRefill(percent int) bool {
	return percent == 0 || slices.Contains(r.content.Rules.RefillPercents, percent)
}

// resupply 讓每位角色依自動補給門檻喝藥，直到達到門檻或藥水用完，回傳供戰報使用的事件。
func (r *Room) resupply() []combat.Event {
	var events []combat.Event
	for _, id := range r.players {
		// 交叉相乘避免整數除法。
		for r.carry[id].HP*100 < r.maxHP(id)*r.refill[id] && r.potions(id) > 0 {
			events = append(events, r.drink(id))
		}
	}
	return events
}

func (r *Room) maxHP(id string) int { return r.base[slices.Index(r.players, id)].MaxHP }

// potion 回傳角色下一瓶要喝的回復藥水：依道具 ID 順序第一種還有剩的。
func (r *Room) potion(id string) (content.Item, bool) {
	for _, itemID := range slices.Sorted(maps.Keys(r.bag[id])) {
		if item := r.content.Items[itemID]; isPotion(item) && r.bag[id][itemID] > 0 {
			return item, true
		}
	}
	return content.Item{}, false
}

// potions 是角色剩下的回復藥水總數。
func (r *Room) potions(id string) int {
	n := 0
	for itemID, quantity := range r.bag[id] {
		if isPotion(r.content.Items[itemID]) {
			n += max(0, quantity)
		}
	}
	return n
}

func isPotion(item content.Item) bool {
	return item.Consumable != nil && item.Consumable.Effect == content.EffectHeal
}

// drink 喝掉一瓶藥水並記錄事件。呼叫端需先確認還有藥水。
func (r *Room) drink(id string) combat.Event {
	item, _ := r.potion(id)
	v := r.carry[id]
	healed := min(combat.Amount(r.maxHP(id), item.Consumable.Ratio), r.maxHP(id)-v.HP)
	v.HP += healed
	r.carry[id] = v
	r.bag[id][item.ID]--
	if r.drunk[id] == nil {
		r.drunk[id] = map[string]int{}
	}
	r.drunk[id][item.ID]++
	e := combat.Event{
		Tick: r.clock, Kind: combat.EventItemUsed, Command: combat.CommandItem,
		ActorID: id, TargetID: id, ItemID: item.ID, Healed: healed, TargetHP: v.HP,
	}
	r.events = append(r.events, e)
	return e
}

// spent 是角色這次結算要扣除的道具：這一關戰鬥中用掉的，加上先前在整備點喝掉的。
func (r *Room) spent(id string) map[string]int {
	if len(r.drunk[id]) == 0 {
		return r.used[id]
	}
	out := maps.Clone(r.drunk[id])
	for item, n := range r.used[id] {
		out[item] += n
	}
	return out
}
