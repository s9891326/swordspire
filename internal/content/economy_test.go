package content

import (
	"os"
	"testing"
)

// stageCoins 是全塔第 n 關擊敗所有敵人可得的晶幣（不含寶箱與任務；召喚物不給晶幣）。
func stageCoins(t *testing.T, c *Content, n int) float64 {
	t.Helper()
	s, ok := c.Rules.Tower.Stage(n)
	if !ok {
		t.Fatalf("第 %d 關沒有內容", n)
	}
	sum := 0
	for _, id := range s.MonsterIDs {
		m, ok := c.Monsters[id]
		if !ok {
			t.Fatalf("怪物 %q 不存在", id)
		}
		sum += m.Rewards.Coins
	}
	return float64(sum) * s.RewardScale
}

// enhanceExpectedCoins 是不加輔助素材、一路選非沉重方向，從 +0 強化到 +target 的期望晶幣
// （失敗降 1 級，+0 失敗維持 +0）。以價值迭代解 E[n] = 費用 + p·E[n+1] + (1−p)·E[n−1]。
func enhanceExpectedCoins(r EnhanceRules, target int) float64 {
	e := make([]float64, target+1)
	for range 100000 {
		for n := target - 1; n >= 0; n-- {
			l := r.Levels[n]
			down := max(n-1, 0)
			e[n] = float64(l.Coins) + l.Success*e[n+1] + (1-l.Success)*e[down]
		}
	}
	return e[0]
}

// 第 1 層晶幣收支目標（ITM-04、CRF）：收入夠製作鱗鋼裝備、飾品並把武器強化到 +5～+7，
// +8 以上的期望費用遠大於整層收入，所以晶幣中後期一直有出口、不會只是累積。
func TestProjectCoinEconomy(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var half, full float64
	for n := 1; n <= 100; n++ {
		coins := stageCoins(t, c, n)
		full += coins
		if n <= 50 {
			half += coins
		}
	}
	t.Logf("第 1 層第 1～50 關晶幣 %.0f，第 1～100 關 %.0f", half, full)
	r := c.Character.Enhance
	for _, target := range []int{5, 7, 10} {
		t.Logf("強化到 +%d 的期望費用 %.0f", target, enhanceExpectedCoins(r, target))
	}

	if half < 4000 {
		t.Errorf("第 1～50 關晶幣收入 %.0f，want ≥ 4000", half)
	}
	if got := enhanceExpectedCoins(r, 10); got < 5*half {
		t.Errorf("強化到 +10 的期望費用 %.0f，want ≥ 第 1～50 關收入的 5 倍（%.0f）", got, 5*half)
	}
	if got := enhanceExpectedCoins(r, 5); got > half {
		t.Errorf("強化到 +5 的期望費用 %.0f，want ≤ 第 1～50 關收入（%.0f），開放第 2 層前要能買得起", got, half)
	}
}
