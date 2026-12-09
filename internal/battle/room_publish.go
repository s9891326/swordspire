package battle

import (
	"maps"
	"reflect"

	"slices"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/narrate"
)

func (r *Room) sendSnapshot(s *Subscriber, style string) {
	if _, ok := r.content.Styles[style]; !ok {
		style = content.StyleMixed
	}
	// 換風格時從第一個事件重播，已顯示的戰報一併換成新風格。
	s.narrator = narrate.New(r.content, style, playerTeam, r.actors)
	var styles []StyleOption
	for _, id := range r.content.StyleIDs() {
		styles = append(styles, StyleOption{ID: id, Name: r.content.Styles[id].Name})
	}
	r.send(s, Message{Type: TypeSnapshot, Data: Snapshot{
		Style:  style,
		Styles: styles,
		You:    s.player,
		Update: r.update(s.player, r.states(), r.narrate(s.narrator, 0)),
	}})
	if r.phase == PhaseRest {
		r.sendRest(s)
	}
}

// sendRest 送出整備點的收穫與可繼續的時間。
func (r *Room) sendRest(s *Subscriber) {
	haul := r.haul[s.player]
	r.send(s, Message{Type: TypeIntermission, Data: Intermission{
		Cleared:    r.floor,
		Next:       r.nextFloor(),
		ContinueAt: int(r.clock) + max(0, r.content.Rules.RestMinTicks-r.restFor),
		Gained:     r.gained[s.player],
		Haul:       Haul{Coins: haul.Coins, Items: r.itemList(haul.Items)},
		Event:      r.found[s.player],
		Potions:    r.potions(s.player),
		Upcoming:   r.preview(r.nextFloor()),
		Opened:     r.preview(r.opened[s.player]),
		Advance:    r.summary[s.player],
		Gear:       r.gearView(s.player),
	}})
}

// preview 回傳第 floor 關的資訊；沒有這一關時是 nil。
func (r *Room) preview(floor int) *StagePreview {
	p, ok := PreviewStage(r.content, floor)
	if !ok {
		return nil
	}
	return &p
}

// narrate 把第 from 個事件起的戰報依各關的參戰者名稱轉成文字。
func (r *Room) narrate(n *narrate.Narrator, from int) []narrate.Line {
	var lines []narrate.Line
	for i, stage := range r.stages {
		end := len(r.events)
		if i+1 < len(r.stages) {
			end = r.stages[i+1].from
		}
		if start := max(from, stage.from); start < end {
			n.SetActors(stage.actors)
			lines = append(lines, n.Narrate(r.events[start:end])...)
		}
	}
	return lines
}

// publish 把目前狀態與第 from 個事件起的戰報送給所有訂閱者。force 為 false 且狀態與戰報都沒變時不送。
func (r *Room) publish(from int, force bool) {
	fighters := r.states()
	if !force && from == len(r.events) && slices.EqualFunc(fighters, r.last, sameFighter) {
		return
	}
	r.last = fighters
	for s := range r.subs {
		r.send(s, Message{Type: TypeEvents, Data: r.update(s.player, fighters, r.narrate(s.narrator, from))})
		if r.phase == PhaseRest && r.restFor == 0 {
			r.sendRest(s)
		}
	}
}

// send 不阻塞房間：跟不上的訂閱者直接移除。
func (r *Room) send(s *Subscriber, m Message) {
	select {
	case s.ch <- m:
	default:
		r.drop(s)
	}
}

// drop 移除訂閱者。這趟進行中角色失去最後一個訂閱者時開始計算重連時限。
func (r *Room) drop(s *Subscriber) {
	delete(r.subs, s)
	close(s.ch)
	if r.phase == PhaseOver {
		return
	}
	for other := range r.subs {
		if other.player == s.player {
			return
		}
	}
	r.away[s.player] = r.content.Rules.ReconnectTicks
}

// update 組出給角色 player 的觀看者的更新。
func (r *Room) update(player string, fighters []Fighter, lines []narrate.Line) Update {
	over := r.phase == PhaseOver
	u := Update{
		Phase:     string(r.phase),
		Floor:     r.floor,
		Tick:      int(r.clock),
		Ended:     over,
		Victory:   over && r.returned,
		Retreat:   r.retreated,
		Advancing: r.phase == PhaseFight && r.push != nil,
		Fighters:  fighters,
		Lines:     make([]Line, len(lines)),
	}
	if over {
		u.Settlement = r.total[player]
		u.Stats = r.runStats()
	}
	for i, l := range lines {
		u.Lines[i] = Line{Seq: l.Seq, Tick: int(l.Tick), Category: l.Category, Text: l.Text,
			Tags: l.Tags, DamageAt: l.DamageAt, DamageLen: l.DamageLen,
			MoveID: l.MoveID, MoveAt: l.MoveAt, MoveLen: l.MoveLen}
		if e := l.Effect; e != nil {
			u.Lines[i].Effect = &Effect{TargetID: e.TargetID, Kind: e.Kind, Amount: e.Amount}
		}
	}
	return u
}

// runStats 依進場順序回傳全隊整趟的戰鬥統計，所有觀看者看到的相同。
func (r *Room) runStats() []Stat {
	tallies := combat.Tallies(r.events)
	out := make([]Stat, len(r.players))
	for i, id := range r.players {
		t := tallies[id]
		out[i] = Stat{ID: id, Name: r.actors[id].Name, Damage: t.Damage, Parries: t.Parries, Taken: t.Taken, Switches: t.Switches}
	}
	return out
}

// states 回傳所有參戰者狀態的副本。
func (r *Room) states() []Fighter {
	out := make([]Fighter, len(r.fighters))
	for i, f := range r.fighters {
		state, _ := r.battle.State(f.ID)
		out[i] = Fighter{
			ID: f.ID, Name: r.actors[f.ID].Name, Team: f.Team,
			HP: state.HP, MaxHP: f.MaxHP, SP: state.SP, MaxSP: f.MaxSP,
			Phase: string(state.Phase), Mode: string(r.modes[f.ID]),
		}
		if state.Phase == combat.PhaseBroken || state.Phase == combat.PhaseStunned {
			out[i].PhaseEnd = int(state.PhaseEnd)
		}
		// 整備點顯示帶到下一關的 HP / SP，包含關卡間事件的影響。
		if v, ok := r.carry[f.ID]; ok && r.phase == PhaseRest {
			out[i].HP, out[i].SP = v.HP, v.SP
			if state.Phase == combat.PhaseDefeated { // 過關後倒地的角色已起身
				out[i].Phase = string(combat.PhaseReady)
			}
		}
		if f.Team != playerTeam {
			out[i].Strike = r.strikes.of(f.ID)
		} else {
			out[i].Weapon = r.weaponView(f.ID)
			if h := r.heroIndex(f.ID); h >= 0 {
				out[i].Level = r.heroes[h].Level
			}
		}
		for _, s := range r.battle.Statuses(f.ID) {
			out[i].Statuses = append(out[i].Statuses, r.content.Template(content.StyleMixed, "label_status_"+string(s), 0))
		}
		for _, p := range r.battle.Parts(f.ID) {
			out[i].Parts = append(out[i].Parts, Part{ID: p.ID, Name: p.Name, HP: p.HP, MaxHP: p.MaxHP, Broken: p.Broken})
		}
		if state.Phase == combat.PhaseWindup || state.Phase == combat.PhaseActive {
			if act, ok := r.acts[f.ID]; ok {
				act.ImpactTick = int(state.PhaseEnd + r.offset)
				out[i].Act = &act
			}
		}
	}
	return out
}

// itemList 依道具 ID 順序列出道具名稱與數量。
func (r *Room) itemList(items map[string]int) []ItemGain {
	out := []ItemGain{}
	for _, id := range slices.Sorted(maps.Keys(items)) {
		if items[id] > 0 {
			out = append(out, ItemGain{Name: r.content.Items[id].Name, Quantity: items[id]})
		}
	}
	return out
}

func (r *Room) actionName(skillID, itemID string) string {
	if item, ok := r.content.Items[itemID]; ok {
		return item.Name
	}
	if s, ok := r.content.Skills[skillID]; ok {
		return s.Name
	}
	return r.content.Template(content.StyleMixed, "label_basic_attack", 0)
}

func sameFighter(a, b Fighter) bool { return reflect.DeepEqual(a, b) }
