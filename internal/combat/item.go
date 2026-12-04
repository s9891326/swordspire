package combat

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// Item 是參戰者帶進戰鬥的一種消耗品。
//
// 在 tick t 接受使用指令時進入前搖並開始冷卻，t+Windup 生效後進入硬直。
// 生效時才消耗一個；前搖中受擊或倒地會中斷，不消耗。
type Item struct {
	ID     string
	Effect content.Effect // EffectHeal、EffectRevive 或 EffectCure
	Ratio  float64        // 回復或起身的 HP 佔最大 HP 的比例，大於 0、不超過 1；EffectCure 為 0
	// Cures 是生效時解除的狀態異常。
	Cures    []content.Status
	Windup   Tick // 至少 1
	Recovery Tick
	Cooldown Tick
	Quantity int
}

// ItemFromContent 將資料檔的消耗品轉成引擎使用的定義；戰鬥中用不到的道具回傳 false。
func ItemFromContent(def content.Item, quantity int) (Item, bool) {
	c := def.Consumable
	if c == nil || quantity < 1 {
		return Item{}, false
	}
	return Item{
		ID: def.ID, Effect: c.Effect, Ratio: c.Ratio, Cures: c.Cures,
		Windup: Tick(c.Windup), Recovery: Tick(c.Recovery), Cooldown: Tick(c.Cooldown),
		Quantity: quantity,
	}, true
}

func (i Item) validate() error {
	switch {
	case i.ID == "":
		return errors.New("缺少 ID")
	case i.Effect != content.EffectHeal && i.Effect != content.EffectRevive && i.Effect != content.EffectCure:
		return fmt.Errorf("未知的效果 %q", i.Effect)
	case i.Effect == content.EffectCure && len(i.Cures) == 0:
		return errors.New("解除狀態的道具至少需要一種狀態異常")
	case i.Effect != content.EffectCure && (!within(i.Ratio, 0, 1) || i.Ratio == 0):
		return errors.New("HP 比例必須大於 0、不超過 1")
	case i.Windup < 1:
		return errors.New("前搖必須至少 1 tick")
	case i.Recovery < 0 || i.Cooldown < 0 || i.Quantity < 0:
		return errors.New("硬直、冷卻與數量不可為負")
	}
	return nil
}

// Amount 是道具依最大 HP 與比例回復（或起身）的量，至少 1。
func Amount(maxHP int, ratio float64) int {
	return max(1, int(math.Round(float64(maxHP)*ratio)))
}

// Quantity 回傳參戰者剩下的道具數量。
func (b *Battle) Quantity(fighterID, itemID string) int {
	f, ok := b.byID[fighterID]
	if !ok {
		return 0
	}
	if i := f.item(itemID); i != nil {
		return i.Quantity
	}
	return 0
}

func (f *fighter) item(id string) *Item {
	i := slices.IndexFunc(f.Items, func(i Item) bool { return i.ID == id })
	if i < 0 {
		return nil
	}
	return &f.Items[i]
}

// acceptItem 處理使用道具的指令。行動者必須存活。
// 回復與解除狀態的道具用在自己或存活的隊友；復活道具只能用在倒地且沒有別人正在救的隊友。
func (b *Battle) acceptItem(actor *fighter, e Event) Event {
	item := actor.item(e.ItemID)
	if item == nil {
		e.Reason = RejectUnknownItem
		return e
	}
	if item.Effect != content.EffectRevive && e.TargetID == "" {
		e.TargetID = actor.ID
	}
	switch {
	case actor.Phase != PhaseReady:
		e.Reason = RejectBusy
	case item.Quantity < 1:
		e.Reason = RejectNoItem
	case item.Effect != content.EffectRevive && !actor.canAid(b.byID[e.TargetID]),
		item.Effect == content.EffectRevive && !b.revivable(actor, b.byID[e.TargetID]):
		e.Reason = RejectInvalidTarget
	case b.tick < actor.itemReadyAt[item.ID]:
		e.Reason = RejectCooldown
	default:
		e.Kind = EventActionStarted
		actor.itemReadyAt[item.ID] = b.tick + item.Cooldown
		actor.action = action{
			kind: CommandItem, itemID: item.ID, recovery: item.Recovery,
			attack: Attack{Interruptible: true},
		}
		actor.Phase = PhaseWindup
		actor.PhaseEnd = b.tick + item.Windup
		actor.TargetID = e.TargetID
		e.ImpactTick = actor.PhaseEnd
	}
	return e
}

// revivable 回報 actor 現在能否對 target 使用復活道具。
func (b *Battle) revivable(actor, target *fighter) bool {
	if target == nil || target == actor || target.Team != actor.Team || target.Phase != PhaseDefeated {
		return false
	}
	return !slices.ContainsFunc(b.order, func(f *fighter) bool {
		return f.usingItem() && f.TargetID == target.ID
	})
}

// canAid 回報 f 能否對 target 使用回復或解除狀態的道具。
func (f *fighter) canAid(target *fighter) bool {
	return target != nil && target.Team == f.Team && target.Phase != PhaseDefeated
}

// usingItem 回報 f 是否在使用道具的前搖中。
func (f *fighter) usingItem() bool {
	return f.Phase == PhaseWindup && f.action.kind == CommandItem
}

// use 讓到期的道具生效並消耗一個。回復或解除狀態的目標在前搖中倒地時落空，不消耗。
func (b *Battle) use(actor *fighter) []Event {
	item := actor.item(actor.action.itemID)
	target := b.byID[actor.TargetID]
	if item.Effect != content.EffectRevive && target.Phase == PhaseDefeated {
		return append([]Event{actor.event(b.tick, EventMissed, target.ID)}, b.recover(actor)...)
	}
	item.Quantity--
	e := Event{
		Tick: b.tick, Kind: EventItemUsed, ActorID: actor.ID, TargetID: target.ID,
		Command: CommandItem, ItemID: item.ID,
	}
	amount := 0
	if item.Effect != content.EffectCure {
		amount = Amount(target.MaxHP, item.Ratio)
	}
	if item.Effect == content.EffectRevive {
		target.State = State{HP: amount, SP: target.SP, Phase: PhaseReady}
		target.pending, target.holding = nil, nil
		e.Healed = amount
	} else {
		e.Healed = min(amount, target.MaxHP-target.HP)
		target.HP += e.Healed
	}
	e.TargetHP = target.HP
	events := []Event{e}
	for _, s := range item.Cures {
		events = append(events, b.cure(target, s)...)
	}
	return append(events, b.recover(actor)...)
}

// chooseItem 讓自動戰鬥角色決定這個 tick 要不要用道具，依序：救倒地的隊友、
// 補自己與隊友的 HP、解除自己與隊友的狀態、替出血者止血。
func (b *Battle) chooseItem(f *fighter) (Command, bool) {
	// 自己優先，隊友依 HP 比例由低到高、同比例依進場順序。
	var allies []*fighter
	for _, other := range b.order {
		if other != f && f.canAid(other) {
			allies = append(allies, other)
		}
	}
	// 交叉相乘比較 HP 比例，避免浮點誤差。
	slices.SortStableFunc(allies, func(x, y *fighter) int { return x.HP*y.MaxHP - y.HP*x.MaxHP })
	allies = append([]*fighter{f}, allies...)

	pick := func(effect content.Effect, targets []*fighter, wants func(Item, *fighter) bool) (Command, bool) {
		for _, target := range targets {
			for _, i := range f.Items {
				if i.Effect == effect && i.Quantity > 0 && b.tick >= f.itemReadyAt[i.ID] && wants(i, target) && !b.tended(f, target, effect) {
					return Command{ActorID: f.ID, Kind: CommandItem, ItemID: i.ID, TargetID: target.ID}, true
				}
			}
		}
		return Command{}, false
	}
	// 交叉相乘避免整數除法。
	below := func(t *fighter, ratio float64) bool { return float64(t.HP) < ratio*float64(t.MaxHP) }

	if c, ok := pick(content.EffectRevive, b.order, func(_ Item, t *fighter) bool { return b.revivable(f, t) }); ok {
		return c, true
	}
	if c, ok := pick(content.EffectHeal, allies, func(_ Item, t *fighter) bool { return below(t, b.rules.Auto.PotionHPRatio) }); ok {
		return c, true
	}
	if c, ok := pick(content.EffectCure, allies, func(i Item, t *fighter) bool { return slices.ContainsFunc(i.Cures, t.has) }); ok {
		return c, true
	}
	return pick(content.EffectHeal, allies, func(i Item, t *fighter) bool {
		return slices.Contains(i.Cures, content.StatusBleed) && t.has(content.StatusBleed) && below(t, b.rules.Auto.BleedPotionHPRatio)
	})
}

// tended 回報是否已有別人正在對 target 使用同類的道具。
func (b *Battle) tended(f, target *fighter, effect content.Effect) bool {
	return slices.ContainsFunc(b.order, func(other *fighter) bool {
		return other != f && other.usingItem() && other.TargetID == target.ID && other.item(other.action.itemID).Effect == effect
	})
}
