package battle

import (
	"context"
	"math/rand/v2"
	"testing"

	"github.com/s9891326/swordspire/internal/combat"
)

// 範圍劍技每段只要打中任一敵人就算 1 次熟練度，不隨命中的敵人數增加（CBT-24）。
func TestAreaSkillProficiencyCountsPerStrike(t *testing.T) {
	c := projectContent(t)
	c.Rules.Tower.Layers[0].Monsters = [][]string{{"gray_wolf", "gray_wolf", "gray_wolf"}} // 第 1 層改為三隻一組
	sawGroup := false
	for floor := 1; floor <= 4; floor++ {
		hero := testHero(c, "rapier")
		hero.SkillIDs = []string{"needle_rain"}
		hero.SP = 400
		var settled []Result
		hero.Settle = func(_ context.Context, r Result) (Settlement, error) {
			settled = append(settled, r)
			return Settlement{}, nil
		}
		r, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(uint64(floor), 1)), WithFloor(floor))
		if err != nil {
			t.Fatal(err)
		}
		for r.phase == PhaseFight && r.clock < 6000 {
			r.clock++
			r.step(context.Background())
		}
		// 範圍劍技各段判定的 tick → 打中的敵人數；其他招式每個命中事件算一段。
		strikes, others := map[combat.Tick]int{}, 0
		for _, e := range r.events {
			if e.Kind != combat.EventHit || e.ActorID != PlayerID(0) {
				continue
			}
			if e.SkillID == "needle_rain" {
				strikes[e.Tick]++
				sawGroup = sawGroup || strikes[e.Tick] > 1
			} else {
				others++
			}
		}
		if len(settled) != 1 {
			t.Fatalf("第 %d 關結算 %d 次，want 1", floor, len(settled))
		}
		if got, want := settled[0].Hits, len(strikes)+others; got != want {
			t.Errorf("第 %d 關熟練度 = %d，want %d（%d 段範圍判定）", floor, got, want, len(strikes))
		}
	}
	if !sawGroup {
		t.Error("第 1～4 關沒有一段範圍劍技同時打中多個敵人，測試失去意義")
	}
}
