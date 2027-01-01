package battle

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// soloLoadout 是單人平衡的測試點（WLD-14）：全塔序號、等級與裝備。weapon 是主手攻擊力（含強化），
// armor 與 shield 是胸甲與盾的防禦，盾只有單手劍＋盾裝備。
type soloLoadout struct {
	stage, level, weapon, armor, shield int
}

// 第 1 層第 1～9 關：起始裝備。單手劍＋盾的胸甲是鋪棉護衣，其他武器是硬皮胸甲（見 hero）。
var soloEarly = []soloLoadout{
	{1, 1, 8, 4, 2}, {2, 1, 8, 4, 2}, {3, 2, 8, 4, 2}, {4, 2, 8, 4, 2}, {5, 3, 8, 4, 2},
	{6, 3, 8, 4, 2}, {7, 4, 8, 4, 2}, {8, 4, 8, 4, 2}, {9, 5, 8, 4, 2},
}

// 三層的樓層 BOSS：鐵製（第 10 關）、鱗鋼（第 20～50 關）、曜石（之後）、天晶（第 3 層第 30 關起）裝備，武器依序強化。
var soloBosses = []soloLoadout{
	{10, 8, 12, 4, 2},
	{20, 13, 20, 8, 4}, {30, 18, 22, 8, 4}, {40, 22, 24, 8, 4}, {50, 26, 26, 8, 4},
	{60, 29, 30, 12, 6}, {70, 32, 32, 12, 6}, {80, 35, 34, 12, 6}, {90, 38, 36, 12, 6}, {100, 41, 36, 12, 6},
	{110, 32, 32, 12, 6}, {120, 35, 34, 12, 6}, {130, 37, 36, 12, 6}, {140, 39, 36, 12, 6}, {150, 41, 38, 12, 6},
	{160, 43, 38, 12, 6}, {170, 45, 40, 12, 6}, {180, 47, 40, 12, 6}, {190, 49, 42, 12, 6}, {200, 50, 42, 12, 6},
	{210, 44, 40, 12, 6}, {220, 47, 42, 12, 6}, {230, 50, 42, 16, 8}, {240, 52, 44, 16, 8}, {250, 54, 44, 16, 8},
	{260, 57, 46, 16, 8}, {270, 60, 46, 16, 8}, {280, 63, 48, 16, 8}, {290, 66, 50, 16, 8}, {300, 69, 50, 16, 8},
}

// hero 依配置組出全自動戰鬥的單人角色：每升一級的 3 屬性點約以力量 2、敏捷 1、體力 1 的
// 比例分配（敏捷與體力各得每級 0.75 點、無條件捨去，其餘給力量），帶起始道具。
func (l soloLoadout) hero(c *content.Content, weapon string) Hero {
	h := testHero(c, weapon)
	h.SkillIDs = h.SkillIDs[:min(c.Character.SkillSlots, len(h.SkillIDs))] // 第 1 層玩家還沒解鎖追加劍技（熟練度 250、400），劍技欄也只有 4 格
	n := l.level - 1
	attrs := c.Rules.Attributes
	h.HP = c.Character.Base.HP + c.Character.PerLevel.HP*n + (n*3/4)*attrs.VitalityHP
	h.SP = c.Character.Base.SP + c.Character.PerLevel.SP*n
	h.Strength += 3*n - 2*(n*3/4)
	h.Agility += n * 3 / 4
	h.Attack = l.weapon
	h.Defense = l.armor + (n*3/4)/attrs.VitalityPerDefense
	if weapon == "sword_shield" {
		h.Defense += l.shield
		if l.stage < 10 {
			h.Defense -= 2 // 鋪棉護衣比硬皮胸甲少 2
		}
	}
	h.Items = map[string]int{}
	for _, s := range c.Character.StarterItems {
		h.Items[s.ItemID] = s.Quantity
	}
	return h
}

// soloWins 以固定亂數種子重複模擬單人打一關，回傳勝場數。直接推進引擎，不經過房間 goroutine。
func soloWins(t *testing.T, c *content.Content, l soloLoadout, weapon string, runs int) int {
	t.Helper()
	wins := 0
	for seed := range uint64(runs) {
		room, err := New(c, []Hero{l.hero(c, weapon)}, rand.New(rand.NewPCG(seed+1, 1)), WithFloor(l.stage))
		if err != nil {
			t.Fatal(err)
		}
		for range instantTicks {
			room.battle.Step()
			if winner, ended := room.battle.Outcome(); ended {
				if winner == playerTeam {
					wins++
				}
				break
			}
		}
	}
	return wins
}

// 單人平衡：第 1 層第 1～9 關單關勝率至少 90%，三層每 10 關的 BOSS 至少 70%，五種起始武器都要達到。
func TestSoloBalance(t *testing.T) {
	c := towerContent(t)
	var weapons []string
	for id := range c.Weapons {
		weapons = append(weapons, id)
	}
	slices.Sort(weapons)
	const runs = 30
	for _, tc := range []struct {
		points  []soloLoadout
		percent int
	}{{soloEarly, 90}, {soloBosses, 70}} {
		for _, l := range tc.points {
			t.Run(fmt.Sprintf("第%d關", l.stage), func(t *testing.T) {
				t.Parallel()
				for _, w := range weapons {
					if wins := soloWins(t, c, l, w, runs); wins*100 < tc.percent*runs {
						t.Errorf("%s（%d 級）勝 %d/%d，want 至少 %d%%", w, l.level, wins, runs, tc.percent)
					} else {
						t.Logf("%s 勝 %d/%d", w, wins, runs)
					}
				}
			})
		}
	}
}

// soloWear 以固定亂數種子重複模擬單人打一關，回傳每場消耗的平均耐久。
func soloWear(t *testing.T, c *content.Content, l soloLoadout, weapon string, runs int) float64 {
	t.Helper()
	const big = 1 << 20
	total := 0
	for seed := range uint64(runs) {
		h := l.hero(c, weapon)
		h.Weapon = &HeroWeapon{EquipmentID: 1, Name: weapon, Durability: big, MaxDurability: big, Attack: l.weapon}
		room, err := New(c, []Hero{h}, rand.New(rand.NewPCG(seed+1, 1)), WithFloor(l.stage))
		if err != nil {
			t.Fatal(err)
		}
		for range instantTicks {
			room.battle.Step()
			if _, ended := room.battle.Outcome(); ended {
				break
			}
		}
		d, _ := room.battle.Durability(PlayerID(0))
		total += big - d
	}
	return float64(total) / float64(runs)
}

// 武器耐久平衡（CRF-10）：鐵製武器在第 1 層第 1～9 關單人可打至少 30 關，各武器能打的關數相近。
func TestSoloDurabilityBalance(t *testing.T) {
	c := towerContent(t)
	weapons := map[string]string{"sword_shield": "iron_sword", "rapier": "iron_rapier", "great_axe": "iron_great_axe", "dagger": "iron_dagger", "spear": "iron_spear"}
	const runs = 30
	lasts := map[string]float64{}
	for w, item := range weapons {
		cap := float64(c.Items[item].Equipment.Durability)
		wear := 0.0
		for _, l := range soloEarly {
			wear += soloWear(t, c, l, w, runs)
		}
		wear /= float64(len(soloEarly))
		lasts[w] = cap / wear
		t.Logf("%s：耐久 %.0f，每關平均耗損 %.1f，可打 %.1f 關", w, cap, wear, lasts[w])
	}
	lo, hi := 1e9, 0.0
	for _, n := range lasts {
		lo, hi = min(lo, n), max(hi, n)
	}
	if lo < 30 {
		t.Errorf("最少只能打 %.1f 關，want 至少 30", lo)
	}
	if hi > lo*1.3 {
		t.Errorf("各武器關數差距過大：%.1f～%.1f，want 最大不超過最小的 1.3 倍", lo, hi)
	}
}

// 前期難度（WLD-14）：第 1 層第 2～9 關，起始武器的普通攻擊每下傷害至少 minEarlyHit，
// 打倒整關（本體加部位的 HP，含關卡倍率）所需的普通攻擊不超過 maxEarlyHits 下。
func TestEarlyStageDamage(t *testing.T) {
	const minEarlyHit, maxEarlyHits = 4, 60
	c := towerContent(t)
	for _, l := range soloEarly[1:] {
		stage, ok := c.Rules.Tower.Stage(l.stage)
		if !ok {
			t.Fatalf("第 %d 關不存在", l.stage)
		}
		for id, w := range c.Weapons {
			h := l.hero(c, id)
			raw := float64(h.Attack+h.Strength*combat.StrengthWeight) * w.BasicAttack.Multiplier
			total := 0.0
			for _, mid := range stage.MonsterIDs {
				m := c.Monsters[mid]
				dmg := int(math.Round(raw)) - m.Stats.Defense
				if dmg < minEarlyHit {
					t.Errorf("第%d關 %s 對%s 每下 %d，want 至少 %d", l.stage, id, m.Name, dmg, minEarlyHit)
					continue
				}
				hp := m.Stats.HP
				for _, p := range m.Parts {
					hp += p.HP
				}
				total += math.Ceil(float64(hp)*stage.StatScale) / float64(dmg)
			}
			if total > maxEarlyHits {
				t.Errorf("第%d關 %s 需要 %.0f 下，want 不超過 %d", l.stage, id, total, maxEarlyHits)
			}
		}
	}
}
