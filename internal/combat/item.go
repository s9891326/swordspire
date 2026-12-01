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
	ID       string
	Effect   content.Effect // EffectHeal 或 EffectRevive
	Ratio    float64        // 回復或起身的 HP 佔最大 HP 的比例，大於 0、不超過 1
	Windup   Tick           // 至少 1
	Recovery Tick
	Cooldown Tick
	Quantity int
}

// ItemFromContent 將資料檔的消耗品轉成引擎使用的定義；戰鬥中用不到的道具回傳 false。
func ItemFromContent(def content.Item, quantity int) (Item, bool) {
	c := def.Consumable
	if c == nil || (c.Effect != content.EffectHeal && c.Effect != content.EffectRevive) || quantity < 1 {
		return Item{}, false
	}
	return Item{
		ID: def.ID, Effect: c.Effect, Ratio: c.Ratio,
		Windup: Tick(c.Windup), Recovery: Tick(c.Recovery), Cooldown: Tick(c.Cooldown),
		Quantity: quantity,
	}, true
}

func (i Item) validate() error {
	switch {
	case i.ID == "":
		return errors.New("缺少 ID")
	case i.Effect != content.EffectHeal && i.Effect != content.EffectRevive:
		return fmt.Errorf("未知的效果 %q", i.Effect)
	case !within(i.Ratio, 0, 1) || i.Ratio == 0:
		return errors.New("HP 比例必須大於 0、不超過 1")
	case i.Windup < 1:
		return errors.New("前搖必須至少 1 tick")
	case i.Recovery < 0 || i.Cooldown < 0 || i.Quantity < 0:
		return errors.New("硬直、冷卻與數量不可為負")
	}
	return nil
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
// 回復道具只能用在自己身上；復活道具只能用在倒地且沒有別人正在救的隊友。
func (b *Battle) acceptItem(actor *fighter, e Event) Event {
	item := actor.item(e.ItemID)
	if item == nil {
		e.Reason = RejectUnknownItem
		return e
	}
	if item.Effect == content.EffectHeal && e.TargetID == "" {
		e.TargetID = actor.ID
	}
	switch {
	case actor.Phase != PhaseReady:
		e.Reason = RejectBusy
	case item.Quantity < 1:
		e.Reason = RejectNoItem
	case item.Effect == content.EffectHeal && e.TargetID != actor.ID,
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

// usingItem 回報 f 是否在使用道具的前搖中。
func (f *fighter) usingItem() bool {
	return f.Phase == PhaseWindup && f.action.kind == CommandItem
}

// use 讓到期的道具生效並消耗一個。
func (b *Battle) use(actor *fighter) []Event {
	item := actor.item(actor.action.itemID)
	target := b.byID[actor.TargetID]
	item.Quantity--
	amount := max(1, int(math.Round(float64(target.MaxHP)*item.Ratio)))
	e := Event{
		Tick: b.tick, Kind: EventItemUsed, ActorID: actor.ID, TargetID: target.ID,
		Command: CommandItem, ItemID: item.ID,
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
	return append([]Event{e}, b.recover(actor)...)
}

// chooseItem 讓自動戰鬥角色決定這個 tick 要不要用道具：先救倒地的隊友，再補自己的 HP。
func (b *Battle) chooseItem(f *fighter) (Command, bool) {
	usable := func(effect content.Effect) (string, bool) {
		for _, i := range f.Items {
			if i.Effect == effect && i.Quantity > 0 && b.tick >= f.itemReadyAt[i.ID] {
				return i.ID, true
			}
		}
		return "", false
	}
	if id, ok := usable(content.EffectRevive); ok {
		for _, target := range b.order {
			if b.revivable(f, target) {
				return Command{ActorID: f.ID, Kind: CommandItem, ItemID: id, TargetID: target.ID}, true
			}
		}
	}
	// 交叉相乘避免整數除法。
	if float64(f.HP) >= b.rules.Auto.PotionHPRatio*float64(f.MaxHP) {
		return Command{}, false
	}
	if id, ok := usable(content.EffectHeal); ok {
		return Command{ActorID: f.ID, Kind: CommandItem, ItemID: id, TargetID: f.ID}, true
	}
	return Command{}, false
}
