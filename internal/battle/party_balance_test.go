package battle

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// partyRun 以固定亂數種子重複模擬 members 位同裝備的角色打一關，回傳勝場數與勝場的平均 tick 數。
func partyRun(t *testing.T, c *content.Content, l soloLoadout, weapon string, members, runs int) (wins int, meanTicks float64) {
	t.Helper()
	total := 0
	for seed := range uint64(runs) {
		heroes := make([]Hero, members)
		for i := range heroes {
			heroes[i] = l.hero(c, weapon)
			heroes[i].Name = string(rune('A' + i))
		}
		room, err := New(c, heroes, rand.New(rand.NewPCG(seed+1, 1)), WithFloor(l.stage))
		if err != nil {
			t.Fatal(err)
		}
		for tick := range instantTicks {
			room.battle.Step()
			if winner, ended := room.battle.Outcome(); ended {
				if winner == playerTeam {
					wins++
					total += tick + 1
				}
				break
			}
		}
	}
	if wins > 0 {
		meanTicks = float64(total) / float64(wins)
	}
	return wins, meanTicks
}

// 組隊人數縮放（PTY-09）：同裝備、同武器下打樓層 BOSS，2～6 人的戰鬥時間不長於單人，
// 6 人也不會秒殺（時間至少是單人的一半），而且勝率不能因為人多而崩掉。
func TestPartyScalingBalance(t *testing.T) {
	c := towerContent(t)
	const runs = 20
	for _, l := range []soloLoadout{soloBosses[0], soloBosses[1], soloBosses[4], soloBosses[20], soloBosses[21]} {
		for _, w := range []string{"sword_shield", "great_axe", "rapier"} {
			t.Run(fmt.Sprintf("第%d關_%s", l.stage, w), func(t *testing.T) {
				t.Parallel()
				_, solo := partyRun(t, c, l, w, 1, runs)
				for n := 2; n <= 6; n++ {
					wins, mean := partyRun(t, c, l, w, n, runs)
					t.Logf("%d 人：勝 %d/%d，平均 %.0f tick（單人 %.0f）", n, wins, runs, mean, solo)
					if mean > solo {
						t.Errorf("%d 人平均 %.0f tick，比單人的 %.0f 長", n, mean, solo)
					}
					if n == 6 && mean < solo/2 {
						t.Errorf("6 人平均 %.0f tick，不到單人 %.0f 的一半（秒殺）", mean, solo)
					}
					if wins*100 < 60*runs {
						t.Errorf("%d 人勝 %d/%d，want 至少 60%%", n, wins, runs)
					}
				}
			})
		}
	}
}
