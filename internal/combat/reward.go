package combat

import "github.com/s9891326/swordspire/internal/content"

// Reward 是一名玩家過關取得的收穫。
type Reward struct {
	Exp   int
	Coins int
	Items map[string]int // 道具 ID → 數量
}

// RollReward 結算擊敗 monsters 的收穫。依怪物順序、掉落表順序，每個掉落項目取一個亂數。
// 只在過關時呼叫；全滅沒有收穫。
func RollReward(monsters []content.Monster, rng Random) Reward {
	r := Reward{Items: map[string]int{}}
	for _, m := range monsters {
		r.Exp += m.Rewards.Exp
		r.Coins += m.Rewards.Coins
		for _, d := range m.Drops {
			if rng.Float64() < d.Chance {
				r.Items[d.ItemID]++
			}
		}
	}
	return r
}

// Haul 是本趟爬塔尚未帶回城鎮的收穫，回城時整份帶回。經驗在過關時就取得，不列入。
type Haul struct {
	Coins int
	Items map[string]int // 道具 ID → 數量
}

// Add 把一關的收穫併入本趟收穫。
func (h *Haul) Add(r Reward) {
	h.Coins += r.Coins
	if h.Items == nil {
		h.Items = map[string]int{}
	}
	for id, n := range r.Items {
		h.Items[id] += n
	}
}

// AfterWipe 回傳全滅後帶得回城鎮的收穫：素材全部失去，晶幣保留一半（捨去小數）。
func (h Haul) AfterWipe() Haul {
	return Haul{Coins: h.Coins / 2, Items: map[string]int{}}
}
