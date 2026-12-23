package account

import (
	"os"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func TestValidate(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	s := NewCharacters(nil, c)
	valid := func() Character {
		out := Character{
			Name: "測試者", WeaponID: "rapier", Level: 3, UnspentPoints: 2, StrengthPoints: 4, Coins: 10,
			UnlockedStages: []int{11}, Items: map[string]int{c.Character.StarterItems[0].ItemID: 1},
			Proficiency: map[string]int{"rapier": 5}, Counters: map[string]int{"kill:x": 1},
			Loadouts:  map[string][]string{"rapier": c.Weapons["rapier"].SkillIDs[:1]},
			Equipment: s.starter(c.Weapons["rapier"]),
		}
		for i := range out.Equipment {
			out.Equipment[i].ID = int64(i + 1)
		}
		return out
	}
	tests := []struct {
		name   string
		change func(*Character)
		ok     bool
	}{
		{"正常", func(*Character) {}, true},
		{"名稱含符號", func(c *Character) { c.Name = "<b>x" }, false},
		{"未知武器", func(c *Character) { c.WeaponID = "gun" }, false},
		{"等級 0", func(c *Character) { c.Level = 0 }, false},
		{"等級過高", func(c *Character) { c.Level = 100000 }, false},
		{"屬性點比等級多", func(c *Character) { c.LuckPoints = 1 }, false},
		{"負的屬性點", func(c *Character) { c.StrengthPoints = -1 }, false},
		{"負的晶幣", func(c *Character) { c.Coins = -1 }, false},
		{"晶幣過多", func(c *Character) { c.Coins = maxAmount + 1 }, false},
		{"樓層過多", func(c *Character) { c.UnlockedStages = make([]int, 100) }, false},
		{"關卡超出範圍", func(c *Character) { c.UnlockedStages = []int{101} }, false},
		{"未知道具", func(c *Character) { c.Items["x"] = 1 }, false},
		{"負的道具", func(c *Character) { c.Items["x"] = -1 }, false},
		{"未知劍技", func(c *Character) { c.Loadouts["rapier"] = []string{"x"} }, false},
		{"未知裝備", func(c *Character) { c.Equipment[0].ItemID = "x" }, false},
		{"裝備沒有編號", func(c *Character) { c.Equipment[0].ID = 0 }, false},
		{"裝備編號重複", func(c *Character) { c.Equipment = append(c.Equipment, c.Equipment[0]) }, false},
		{"裝在錯的欄位", func(c *Character) { c.Equipment[0].Slot = SlotBody }, false},
		{"能力值過高", func(c *Character) { c.Equipment[0].Attack = maxGearStat + 1 }, false},
		{"耐久超過上限", func(c *Character) { c.Equipment[0].Durability = c.Equipment[0].MaxDurability + 1 }, false},
		{"武器沒有耐久", func(c *Character) { c.Equipment[0].Durability = 0 }, false},
		{"強化等級與紀錄不符", func(c *Character) { c.Equipment[0].Enhance = 3 }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := valid()
			tt.change(&c)
			if err := s.Validate(c); (err == nil) != tt.ok {
				t.Errorf("Validate = %v，want ok=%v", err, tt.ok)
			}
		})
	}
}
