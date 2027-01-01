package battle

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/content"
)

// loadout 是某個樓層 BOSS 的推薦配置：等級、分配到力量與敏捷的屬性點、武器攻擊與防禦。
type loadout struct {
	floor, level, strength, agility, attack, defense int
	weapons                                          []string
}

// 樓層 BOSS 第一次出現的關（全塔序號）：第 1 層第 10、20 關、第 2 層第 10 關與第 3 層第 10、20 關。
const (
	kingStage     = 10
	queenStage    = 20
	colossusStage = 110
	drakeStage    = 210
	duelistStage  = 220
)

var recommended = []loadout{
	// 鐵製武器與硬皮胸甲。
	{kingStage, 10, 14, 13, 8, 8, []string{"sword_shield", "rapier", "great_axe", "rapier"}},
	// 鱗鋼裝備。
	{queenStage, 18, 27, 24, 14, 12, []string{"sword_shield", "spear", "great_axe", "dagger"}},
	// 曜石裝備。
	{colossusStage, 26, 39, 36, 22, 16, []string{"sword_shield", "spear", "great_axe", "dagger"}},
	// 天晶裝備。
	{drakeStage, 32, 48, 45, 30, 22, []string{"sword_shield", "spear", "great_axe", "dagger"}},
	{duelistStage, 32, 48, 45, 30, 22, []string{"sword_shield", "spear", "great_axe", "dagger"}},
}

// party 依推薦配置組成全員自動戰鬥的隊伍，各帶 3 瓶回復藥水與 1 顆復活水晶。
func (l loadout) party(c *content.Content) []Hero {
	heroes := make([]Hero, len(l.weapons))
	for i, w := range l.weapons {
		hero := testHero(c, w)
		hero.Name = w
		hero.HP = c.Character.Base.HP + c.Character.PerLevel.HP*(l.level-1)
		hero.SP = c.Character.Base.SP + c.Character.PerLevel.SP*(l.level-1)
		hero.Strength += l.strength
		hero.Agility += l.agility
		hero.Attack = l.attack
		hero.Defense = l.defense
		hero.Items = map[string]int{"healing_potion": 3, "revive_crystal": 1}
		heroes[i] = hero
	}
	return heroes
}

// recommendedParty 是赤斧犬人王的推薦配置。
func recommendedParty(c *content.Content) []Hero { return recommended[0].party(c) }

// bossLength 讓推薦隊伍在 seed 下打該層 BOSS，回傳戰鬥長度（tick）與是否獲勝。
func bossLength(t *testing.T, c *content.Content, l loadout, seed uint64) (int, bool) {
	t.Helper()
	room, err := New(c, l.party(c), rand.New(rand.NewPCG(seed, 1)), WithFloor(l.floor))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, "brief")
	snapshot(t, s)
	for n := 1; n <= 20000; n++ {
		ticks <- time.Time{}
		flush(t, r)
		if u := drain(t, s); u.Phase != "" && u.Phase != string(PhaseFight) {
			return n, u.Phase == string(PhaseRest)
		}
	}
	t.Fatal("戰鬥沒有結束")
	return 0, false
}

// 樓層 BOSS 在 4 人、推薦配置下，戰鬥長度目標 5～10 分鐘（3000～6000 tick）。
// 以資料檔的原始數值驗證（不含層與關的成長倍率；兩層百關的平衡在 WLD-14 重定）。
func TestBossFightLength(t *testing.T) {
	c := flatContent(t)
	for _, l := range recommended {
		for seed := uint64(1); seed <= 5; seed++ {
			n, won := bossLength(t, c, l, seed)
			t.Logf("第 %d 關 seed %d: %d tick（%.1f 分鐘），過關 %v", l.floor, seed, n, float64(n)/600, won)
			if !won || n < 3000 || n > 6000 {
				t.Errorf("第 %d 關 seed %d: %d tick，過關 %v，want 過關且介於 3000 與 6000 tick", l.floor, seed, n, won)
			}
		}
	}
}
