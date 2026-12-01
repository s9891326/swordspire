package battle

import (
	"context"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// 受傷的角色自動喝藥：行動顯示道具名稱、戰報敘述回復量，消耗量交給結算。
func TestItemsUsedInBattle(t *testing.T) {
	c := projectContent(t)
	c.Rules.Auto.PotionHPRatio = 1 // 受傷就喝
	w := c.Weapons["rapier"]
	w.DefenseChance = content.DefenseChance{} // 不防禦，保證受傷
	c.Weapons["rapier"] = w

	// 怪物撐久一點且招式不可打斷，確保角色挨打。
	def := c.Monsters["gray_wolf"]
	def.Stats.HP = 800
	c.Monsters["gray_wolf"] = def
	for _, m := range def.Moves {
		skill := c.Skills[m.SkillID]
		skill.Interruptible = false
		c.Skills[m.SkillID] = skill
	}

	hero := testHero(c, "rapier")
	hero.Items = map[string]int{"healing_potion": 2, "wolf_pelt": 3, "antidote": 1}
	var result Result
	hero.Settle = func(_ context.Context, r Result) (Settlement, error) {
		result = r
		return Settlement{}, nil
	}
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, content.StyleMixed)
	snapshot(t, s)
	updates := finish(t, r, ticks, s)

	healed, shown := 0, false
	for _, u := range updates {
		for _, l := range u.Lines {
			if strings.Contains(l.Text, "回復藥水 +") {
				healed++
			}
		}
		for _, f := range u.Fighters {
			shown = shown || (f.Act != nil && f.Act.Name == "回復藥水")
		}
	}
	if healed == 0 || !shown {
		t.Fatalf("戰報喝藥 %d 次，顯示行動 %v", healed, shown)
	}
	if len(result.Used) != 1 || result.Used["healing_potion"] != healed {
		t.Errorf("消耗 = %v，戰報 %d 次", result.Used, healed)
	}
}
