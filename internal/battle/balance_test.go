package battle

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/content"
)

// recommendedParty 是第 5 層的推薦配置：10 級、已分配屬性點、鐵製武器與硬皮胸甲，
// 三種武器各一人再加一把細劍，全員自動戰鬥、各帶 3 瓶回復藥水。
func recommendedParty(c *content.Content) []Hero {
	weapons := []string{"sword_shield", "rapier", "great_axe", "rapier"}
	heroes := make([]Hero, len(weapons))
	for i, w := range weapons {
		hero := testHero(c, w)
		hero.Name = w
		const level = 10
		hero.HP = c.Character.Base.HP + c.Character.PerLevel.HP*(level-1)
		hero.SP = c.Character.Base.SP + c.Character.PerLevel.SP*(level-1)
		hero.Strength += 14
		hero.Agility += 13
		hero.Attack = 8
		hero.Defense = 8
		hero.Items = map[string]int{"healing_potion": 3, "revive_crystal": 1}
		heroes[i] = hero
	}
	return heroes
}

// bossLength 讓推薦隊伍在 seed 下打第 5 層 BOSS，回傳戰鬥長度（tick）與是否獲勝。
func bossLength(t *testing.T, c *content.Content, seed uint64) (int, bool) {
	t.Helper()
	room, err := New(c, recommendedParty(c), rand.New(rand.NewPCG(seed, 1)), WithFloor(5))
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

// 第 5 層 BOSS 在 4 人、推薦配置下，戰鬥長度目標 5～10 分鐘（3000～6000 tick）。
func TestBossFightLength(t *testing.T) {
	c := towerContent(t)
	for seed := uint64(1); seed <= 5; seed++ {
		n, won := bossLength(t, c, seed)
		t.Logf("seed %d: %d tick（%.1f 分鐘），過關 %v", seed, n, float64(n)/600, won)
		if !won || n < 3000 || n > 6000 {
			t.Errorf("seed %d: %d tick，過關 %v，want 過關且介於 3000 與 6000 tick", seed, n, won)
		}
	}
}
