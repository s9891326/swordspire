package battle

import (
	"context"
	"log/slog"

	"slices"
	"sync"
	"time"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/narrate"
)

func (r *Room) step(ctx context.Context) {
	defer r.measure()()
	from := len(r.events)
	r.advance(ctx)
	r.publish(from, false)
}

// measure 開始計時一個 tick，回傳的函式回報扣掉結算存檔後的處理時間。
func (r *Room) measure() func() {
	if r.observer == nil {
		return func() {}
	}
	start, saving := time.Now(), r.saving
	return func() { r.observer.ObserveTick(time.Since(start) - (r.saving - saving)) }
}

// fastForward 不等 tick，把這一關一次打完（或打到上限為止），連續推進時接著打後面的關，
// 再一次送出全部戰報。超過上限的那一關之後依 tick 進行，打完即停止推進。
func (r *Room) fastForward(ctx context.Context) {
	from := len(r.events)
	for r.phase == PhaseFight {
		if r.clock-r.offset >= r.limit {
			if r.push != nil {
				r.push.overran = true
			}
			break
		}
		r.clock++
		done := r.measure()
		r.advance(ctx)
		done()
	}
	r.publish(from, true)
}

// advance 推進戰鬥一個 tick 並處理事件與勝負，事件記在 r.events；廣播由呼叫端負責。
func (r *Room) advance(ctx context.Context) {
	raw := r.battle.Step()
	events := make([]combat.Event, len(raw))
	for i, e := range raw {
		e.Tick += r.offset
		if e.ImpactTick > 0 {
			e.ImpactTick += r.offset
		}
		events[i] = e
	}
	r.events = append(r.events, events...)
	for _, e := range events {
		switch e.Kind {
		case combat.EventActionStarted:
			if e.ImpactTick == 0 { // 只有攻擊與道具帶生效時間；防禦的前搖不顯示招式
				delete(r.acts, e.ActorID)
				continue
			}
			r.strikes.started(e.ActorID)
			r.acts[e.ActorID] = Act{SkillID: e.SkillID, Name: r.actionName(e.SkillID, e.ItemID), Telegraph: e.Telegraph, TargetID: e.TargetID}
		case combat.EventFeinted:
			delete(r.acts, e.ActorID) // 收招了，預兆倒數跟著消失
		case combat.EventHit:
			if r.hitAt[e.ActorID] != e.Tick {
				r.hits[e.ActorID]++
				r.hitAt[e.ActorID] = e.Tick
			}
			r.strikes.resolved(e, r.acts[e.ActorID].Name)
		case combat.EventParried, combat.EventDodged:
			r.strikes.resolved(e, r.acts[e.ActorID].Name)
		case combat.EventSummoned:
			// 小怪是戰鬥中途加入的：補上狀態列與戰報用的名稱。
			if f, ok := r.battle.Fighter(e.TargetID); ok {
				r.fighters = append(r.fighters, f)
				r.actors[f.ID] = narrate.Actor{Name: r.content.Monsters[e.MonsterID].Name, Team: monsterTeam, MaxHP: f.MaxHP}
			}
		case combat.EventFled:
			// 逃走的敵人移出狀態列；名稱仍留給戰報。
			r.fighters = slices.DeleteFunc(r.fighters, func(f combat.Fighter) bool { return f.ID == e.ActorID })
			delete(r.acts, e.ActorID)
		case combat.EventItemUsed:
			if r.used[e.ActorID] == nil {
				r.used[e.ActorID] = map[string]int{}
			}
			r.used[e.ActorID][e.ItemID]++
		case combat.EventModeChanged:
			r.modes[e.ActorID] = e.Mode
		}
	}
	if winner, ended := r.battle.Outcome(); ended {
		r.endStage(ctx, winner == playerTeam)
	} else if r.clock-r.offset >= combat.Tick(r.content.Rules.StageTimeLimit) {
		r.retreat(ctx, RetreatTimeout)
	}
}

// bossDrops 回傳過關時的額外掉落：被破壞部位的掉落（每位角色各自擲骰），
// 以及擊倒怪物的角色獨得的最後一擊掉落（角色 ID → 掉落）。全滅時沒有。
func (r *Room) bossDrops(victory bool) (parts []content.Drop, lastHits map[string][]content.Drop) {
	if !victory {
		return nil, nil
	}
	lastHits = map[string][]content.Drop{}
	for i, def := range r.opponents {
		id := monsterID(i)
		for _, state := range r.battle.Parts(id) {
			if !state.Broken {
				continue
			}
			for _, p := range def.Parts {
				if p.ID == state.ID {
					parts = append(parts, p.Drops...)
				}
			}
		}
		if killer := r.battle.Killer(id); def.LastHitDrop != nil && killer != "" && r.actors[killer].Team == playerTeam {
			lastHits[killer] = append(lastHits[killer], *def.LastHitDrop)
		}
	}
	return parts, lastHits
}

// endStage 在一關分出勝負時結算。過關：經驗、熟練度與消耗的道具立即入帳，晶幣與掉落
// 進入本趟收穫，進入整備點（全員離線時直接回城）。全滅：失去全部素材與一半晶幣，這趟結束。
// 活動挑戰只有一關：勝利時獎勵全部立即入帳，這趟結束。
// 進入整備點時可能遇到關卡間事件；連續推進中沒有停下的理由時直接開打下一關。
func (r *Room) endStage(ctx context.Context, victory bool) {
	results := make([]Result, len(r.players))
	defeated := r.defeated()
	partDrops, lastHits := r.bossDrops(victory)
	event := r.floor == content.EventFloor
	tallies := combat.Tallies(r.events[r.stageFrom:])
	for i, id := range r.players {
		results[i] = Result{Victory: victory, Wiped: !victory, Hits: r.hits[id], Used: r.spent(id), Tally: tallies[id]}
		r.noteWear(id, &results[i])
		if victory {
			results[i].Kills = map[string]int{}
			for _, def := range defeated {
				results[i].Kills[def.ID]++
			}
		}
		if victory && !event {
			results[i].Cleared = r.floor
			r.best = max(r.best, r.floor)
			results[i].Unlocks = r.content.Rules.Tower.Unlocks(r.floor) // 所有參戰者都解鎖，倒地的也算
			r.noteOpened(id, results[i].Unlocks)
		}
		for item, n := range r.used[id] {
			r.bag[id][item] -= n
		}
		if !victory {
			continue
		}
		// 擲骰留在房間 goroutine 依角色順序進行，結果可由種子重現。
		reward := combat.RollReward(defeated, r.dropRate[id], r.rng)
		reward.AddItems(combat.RollDrops(partDrops, r.dropRate[id], r.rng))
		for _, d := range lastHits[id] {
			if p := d.Chance * r.dropRate[id]; p >= 1 || r.rng.Float64() < p {
				reward.Items[d.ItemID]++
			}
		}
		if event {
			results[i].Reward, results[i].EventKill = reward, true
			continue
		}
		results[i].Reward.Exp = reward.Exp
		r.haul[id].Add(reward)
		state, _ := r.battle.State(id)
		r.carry[id] = combat.Vitals{HP: max(1, state.HP), SP: state.SP}
	}
	if !victory {
		for i, id := range r.players {
			kept := r.haul[id].AfterWipe()
			results[i].Reward.Coins, results[i].Reward.Items = kept.Coins, kept.Items
		}
	}
	clear(r.broke)
	saved := r.save(ctx, results, !victory || event)
	for i, id := range r.players {
		r.applyWear(id, results[i])
	}
	for i, id := range r.players {
		r.gained[id] = saved[i]
	}
	if victory {
		r.reportBossClear(ctx)
	}
	r.hits = map[string]int{}
	r.hitAt = map[string]combat.Tick{}
	r.used = map[string]map[string]int{}
	clear(r.drunk)

	switch {
	case !victory:
		for _, id := range r.players {
			r.noteLoss(id)
		}
		r.push = nil
		r.finishRun(ctx, false)
	case event:
		r.finishRun(ctx, true)
	case r.deserted():
		r.leave(ctx, false)
	default:
		// 戰鬥中臨時改變的模式在整備點恢復成原本的選擇。
		for _, id := range r.players {
			r.modes[id] = r.chosen[id]
		}
		r.phase, r.restFor = PhaseRest, 0
		// 自動補給在關卡間事件之後：陷阱扣掉的 HP 也補得回來。
		r.stageEvent()
		r.resupply()
		r.afterStage(saved)
	}
}

// defeated 回傳過關時算作擊倒的敵人：逃走的沒有獎勵，也不計入擊倒數。
func (r *Room) defeated() []content.Monster {
	var out []content.Monster
	for i, def := range r.opponents {
		if !r.battle.Fled(monsterID(i)) {
			out = append(out, def)
		}
	}
	return out
}

// noteOpened 記下這次解鎖中第一次開放的新層。
func (r *Room) noteOpened(id string, unlocks []int) {
	for _, floor := range unlocks {
		if layer, _ := r.content.Rules.Tower.Split(floor); layer > r.layers[id] {
			r.layers[id], r.opened[id] = layer, floor
		}
	}
}

// leave 讓全隊回城：本趟收穫全部入帳，這趟結束。voided 為 true 代表進行中的關卡作廢
// （中止爬塔）：這一關沒有獎勵也不扣戰鬥中用的道具，但主手武器的磨損與碎裂照常保存，
// 戰鬥中已碎裂的武器不會回到角色身上。
func (r *Room) leave(ctx context.Context, voided bool) {
	results := make([]Result, len(r.players))
	for i, id := range r.players {
		// 只扣先前在整備點喝掉的藥水。
		results[i] = Result{Victory: true, Reward: combat.Reward{Coins: r.haul[id].Coins, Items: r.haul[id].Items}, Used: r.drunk[id]}
		if voided {
			r.noteWear(id, &results[i])
		}
	}
	r.save(ctx, results, true)
	clear(r.drunk)
	r.finishRun(ctx, true)
}

// finishRun 結束這趟。先關閉再廣播：收到結束訊息的訂閱者一定看得到 Over 已關閉，
// 結算在這之前完成，下一趟讀到的是更新後的角色。
func (r *Room) finishRun(ctx context.Context, returned bool) {
	if r.runLog != nil && r.floor != content.EventFloor {
		// 在改階段之前取武器：全滅時看引擎的即時耐久，碎裂的武器記為拳頭。
		run := r.runRecord(!returned)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
		r.runLog(ctx, run)
		cancel()
	}
	r.phase, r.returned = PhaseOver, returned
	close(r.over)
}

// runRecord 整理這一趟的排行紀錄。
func (r *Room) runRecord(wiped bool) RunLog {
	run := RunLog{Start: r.start, Best: r.best, End: r.best, Wiped: wiped, Members: make([]RunMember, 0, len(r.players))}
	if wiped {
		run.End = r.floor
	}
	for i, id := range r.players {
		m := RunMember{Name: r.heroes[i].Name}
		if w := r.weaponView(id); w != nil {
			m.Weapon, m.Kind = w.Name, w.Kind
		} else {
			weapon := r.content.Weapons[r.heroes[i].WeaponID].Name
			m.Weapon, m.Kind = weapon, weapon
		}
		run.Members = append(run.Members, m)
	}
	return run
}

// noteLoss 在全滅時把失去的晶幣與素材記在這趟的結算上。
func (r *Room) noteLoss(id string) {
	total := r.total[id]
	if total == nil {
		return
	}
	kept := r.haul[id].AfterWipe()
	total.LostCoins = r.haul[id].Coins - kept.Coins
	total.LostItems = r.itemList(r.haul[id].Items)
}

// save 保存各角色的結果，回傳這次保存的結算（沒有保存函式，或沒有內容且 force 為 false 時為 nil），並累計到整趟的結算。
// 連線中斷不取消保存。
func (r *Room) save(ctx context.Context, results []Result, force bool) []*Settlement {
	defer func(start time.Time) { r.saving += time.Since(start) }(time.Now())
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	saved := make([]*Settlement, len(r.players))
	var wg sync.WaitGroup
	for i, id := range r.players {
		settle, result := r.settles[id], results[i]
		if settle == nil || (!force && result.empty()) {
			continue
		}
		wg.Go(func() {
			s, err := settle(ctx, result)
			if err != nil {
				slog.Error("戰鬥結算失敗", "player", id, "result", result, "error", err)
				s = Settlement{}
			}
			s.Saved = err == nil
			saved[i] = &s
		})
	}
	wg.Wait()
	for i, id := range r.players {
		if saved[i] == nil {
			continue
		}
		if r.total[id] == nil {
			r.total[id] = &Settlement{Saved: true, Items: []ItemGain{}, Used: []ItemGain{}, Unlocked: []string{}}
		}
		r.total[id].merge(*saved[i])
	}
	return saved
}

// 撤退（Update.Retreat）的原因。
const (
	RetreatOrder    = "order"    // 隊長在戰鬥中下令撤退
	RetreatTimeout  = "timeout"  // 這一關進行滿 stage_time_limit 仍未分出勝負
	RetreatDeserted = "deserted" // 戰鬥中所有人離線且超過重連時限
)

// retreat 在關卡進行中讓全隊撤退，這趟結束：進行中的關卡作廢，沒有經驗與掉落，
// 但已用掉的道具、武器磨損與命中熟練度照常結算；本趟收穫的素材全部帶回，
// 晶幣只保留 retreat_coin_ratio（捨去小數），失去的部分記在結算上。
func (r *Room) retreat(ctx context.Context, reason string) {
	results := make([]Result, len(r.players))
	kept := make([]int, len(r.players))
	tallies := combat.Tallies(r.events[r.stageFrom:])
	for i, id := range r.players {
		kept[i] = int(float64(r.haul[id].Coins) * r.content.Rules.RetreatCoinRatio)
		results[i] = Result{Hits: r.hits[id], Used: r.spent(id), Tally: tallies[id],
			Reward: combat.Reward{Coins: kept[i], Items: r.haul[id].Items}}
		r.noteWear(id, &results[i])
	}
	r.save(ctx, results, true)
	for i, id := range r.players {
		if total := r.total[id]; total != nil {
			total.LostCoins = r.haul[id].Coins - kept[i]
		}
	}
	clear(r.drunk)
	r.push = nil
	r.retreated = reason
	r.finishRun(ctx, true)
}

// reportBossClear 在剛通過的關是 BOSS 關時回報（限時活動挑戰不算）。
func (r *Room) reportBossClear(ctx context.Context) {
	if r.bossClear == nil || r.floor == content.EventFloor {
		return
	}
	if s, ok := r.content.Rules.Tower.Stage(r.floor); !ok || !s.Boss {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	r.bossClear(ctx, r.floor, r.runRecord(false).Members)
}
