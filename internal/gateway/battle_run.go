package gateway

import (
	"context"
	"log/slog"
	"maps"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
)

// hero 是帳號角色進場時的設定。
func (g *Gateway) hero(accountID int64, sheet account.Sheet) battle.Hero {
	return battle.Hero{
		Name: sheet.Name, Level: sheet.Level, WeaponID: g.heroWeaponID(sheet), SkillIDs: sheet.SkillIDs,
		HP: sheet.Stats.HP, SP: sheet.Stats.SP, Attack: sheet.Stats.Attack, Defense: sheet.Stats.Defense,
		Strength: sheet.Stats.Strength, Agility: sheet.Stats.Agility, Effects: sheet.Stats.Effects,
		Spirit: sheet.Stats.Spirit, Luck: sheet.Stats.Luck,
		Layers:  g.content.Rules.Tower.OpenLayers(sheet.UnlockedStages),
		Items:   maps.Clone(sheet.Items),
		Settle:  g.settle(accountID),
		Refill:  g.refill(accountID),
		Abandon: func() { g.parties.Expire(accountID) },
		OffHand: offHandName(g.content, sheet),
		Spares:  g.spares(sheet),
		Weapon:  g.heroWeapon(sheet),
		Equip:   g.equip(accountID),
	}
}

// loggable 回傳去掉結算函式的副本，供日誌記錄。
func loggable(heroes []battle.Hero) []battle.Hero {
	out := slices.Clone(heroes)
	for i := range out {
		out[i].Settle, out[i].Abandon, out[i].Equip = nil, nil, nil
	}
	return out
}

// newRoom 以新的隨機種子建立戰鬥房間；accounts 是各角色的帳號，與 heroes 同順序。
func (g *Gateway) newRoom(heroes []battle.Hero, accounts []int64, floor int) (*battle.Room, [2]uint64, error) {
	seeds := [2]uint64{rand.Uint64(), rand.Uint64()}
	start := battle.WithFloor(floor)
	if floor == content.EventFloor {
		start = battle.WithEventBoss()
	}
	opts := []battle.Option{start, battle.WithObserver(g.opts.Metrics), g.instant()}
	if g.opts.Runs != nil {
		opts = append(opts, battle.WithRunLog(g.logRun(accounts)), battle.WithBossClear(g.logBossClear(accounts)))
	}
	room, err := battle.New(g.content, heroes, rand.New(rand.NewPCG(seeds[0], seeds[1])), opts...)
	return room, seeds, err
}

// logRun 把一趟爬塔交給排行榜保存（WLD-16）；失敗只寫日誌，不影響結算。
func (g *Gateway) logRun(accounts []int64) func(context.Context, battle.RunLog) {
	return func(ctx context.Context, log battle.RunLog) {
		run := account.TowerRun{StartFloor: log.Start, BestFloor: log.Best, EndFloor: log.End, Wiped: log.Wiped}
		run.Members = runMembers(accounts, log.Members)
		if err := g.opts.Runs.Record(ctx, run); err != nil {
			slog.Error("保存爬塔紀錄失敗", "error", err)
		}
	}
}

// logBossClear 把通過 BOSS 關的隊伍交給首殺紀錄榜（WLD-08）；失敗只寫日誌，不影響爬塔。
func (g *Gateway) logBossClear(accounts []int64) func(context.Context, int, []battle.RunMember) {
	return func(ctx context.Context, floor int, members []battle.RunMember) {
		if err := g.opts.Runs.RecordFirstClear(ctx, floor, runMembers(accounts, members)); err != nil {
			slog.Error("保存首殺紀錄失敗", "floor", floor, "error", err)
		}
	}
}

// runMembers 為房間回報的隊員補上帳號；兩者同順序。
func runMembers(accounts []int64, members []battle.RunMember) []account.RunMember {
	var out []account.RunMember
	for i, m := range members {
		if i >= len(accounts) {
			break
		}
		out = append(out, account.RunMember{AccountID: accounts[i], Name: m.Name, Weapon: m.Weapon, WeaponKind: m.Kind})
	}
	return out
}

// run 啟動房間；成員需先用 watch 訂閱。finished 非 nil 時在分出勝負或房間結束後呼叫一次。
// 只能由進行中的連線呼叫。閘道關閉中時房間會立即中止並結算。
func (g *Gateway) run(room *battle.Room, finished func()) {
	g.mu.Lock()
	tracked := !g.closed
	if tracked {
		g.rooms.Add(1)
	}
	g.mu.Unlock()
	g.opts.Metrics.RoomStarted()
	g.conns.Go(func() {
		if tracked {
			defer g.rooms.Done()
		}
		defer g.opts.Metrics.RoomEnded()
		ticker := time.NewTicker(g.opts.TickInterval)
		defer ticker.Stop()
		room.Run(g.drain, ticker.C)
		g.endTrips(room)
	})
	if finished == nil {
		return
	}
	g.conns.Go(func() {
		select {
		case <-room.Over():
		case <-room.Done():
		}
		finished()
	})
}

// settle 把戰鬥結果存進帳號的角色。
func (g *Gateway) settle(accountID int64) battle.Settle {
	return func(ctx context.Context, r battle.Result) (battle.Settlement, error) {
		gain := account.Gain{
			WeaponID: r.WeaponID, Proficiency: r.Hits,
			Wear: account.Wear{EquipmentID: r.EquipmentID, Amount: r.Wear, Broken: r.Broken},
			Exp:  r.Reward.Exp, Coins: r.Reward.Coins, Items: r.Reward.Items, Used: r.Used, Unlocks: r.Unlocks,
			Kills: r.Kills, EventKill: r.EventKill,
			Record: account.Record{
				HighestFloor: r.Cleared, Damage: r.Tally.Damage, Taken: r.Tally.Taken,
				Parries: r.Tally.Parries, Switches: r.Tally.Switches,
			},
		}
		if r.Cleared > 0 {
			gain.Record.Clears = 1
		}
		if r.Wiped {
			gain.Record.Wipes = 1
		}
		p, err := g.characters.Settle(ctx, accountID, gain)
		if err != nil {
			return battle.Settlement{}, err
		}
		out := battle.Settlement{
			Exp: gain.Exp, Coins: gain.Coins, Proficiency: gain.Proficiency,
			Level: p.Level, LevelsGained: p.LevelsGained, PointsGained: p.PointsGained,
			Items: g.itemList(withBonus(gain.Items, p.Bonus)), Used: g.itemList(gain.Used), Unlocked: []string{},
		}
		for _, id := range p.Unlocked {
			out.Unlocked = append(out.Unlocked, g.content.Skills[id].Name)
		}
		out.Broken = p.Broken
		return out, nil
	}
}

// withBonus 回傳 items 加上 bonus 的副本。
func withBonus(items, bonus map[string]int) map[string]int {
	out := map[string]int{}
	maps.Copy(out, items)
	for id, n := range bonus {
		out[id] += n
	}
	return out
}

// itemList 依道具 ID 順序列出道具名稱與數量。
func (g *Gateway) itemList(items map[string]int) []battle.ItemGain {
	out := []battle.ItemGain{}
	for _, id := range slices.Sorted(maps.Keys(items)) {
		out = append(out, battle.ItemGain{Name: g.content.Items[id].Name, Quantity: items[id]})
	}
	return out
}

// instant 回傳讓房間立即打完每一關的選項；Live 時不加。
func (g *Gateway) instant() battle.Option {
	if g.opts.Live {
		return func(*battle.Room) {}
	}
	return battle.WithInstant()
}
