package combat

// Tally 是一位參戰者在一段戰鬥中的統計（PTY-11）。
type Tally struct {
	Damage   int // 造成的傷害：命中與自己施加的狀態異常傷害
	Taken    int // 承受的傷害：被命中與狀態異常傷害
	Parries  int // 招架成功的次數，多段攻擊逐段計
	Switches int // 切換接手的次數
}

// Tallies 依事件統計各參戰者，以參戰者 ID 索引；沒有任何紀錄的參戰者不在其中。
// 傷害取事件上的數值（與戰報相同），超過目標剩餘 HP 的部分也計入。
func Tallies(events []Event) map[string]Tally {
	out := map[string]Tally{}
	add := func(id string, change func(*Tally)) {
		if id == "" {
			return
		}
		t := out[id]
		change(&t)
		out[id] = t
	}
	// 一次接手有多位招架者時會有多個事件，同一 tick 同一人只算一次。
	type takeover struct {
		tick  Tick
		actor string
	}
	switched := map[takeover]bool{}
	for _, e := range events {
		switch e.Kind {
		case EventHit:
			add(e.ActorID, func(t *Tally) { t.Damage += e.Damage })
			add(e.TargetID, func(t *Tally) { t.Taken += e.Damage })
		case EventStatusDamage: // ActorID 是受害者，TargetID 是施加者
			add(e.TargetID, func(t *Tally) { t.Damage += e.Damage })
			add(e.ActorID, func(t *Tally) { t.Taken += e.Damage })
		case EventParried: // TargetID 是招架者
			add(e.TargetID, func(t *Tally) { t.Parries++ })
		case EventSwitched:
			if k := (takeover{e.Tick, e.ActorID}); !switched[k] {
				switched[k] = true
				add(e.ActorID, func(t *Tally) { t.Switches++ })
			}
		}
	}
	return out
}
