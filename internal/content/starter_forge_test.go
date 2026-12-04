package content

import (
	"os"
	"slices"
	"testing"
)

// 五種武器都要有一條只用開頭幾關素材的鐵製配方，讓玩家一開始就能試名字（CRF-08）。
func TestEveryWeaponHasEarlyNamedRecipe(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	early := []string{"wolf_fang", "wolf_pelt", "beetle_shell", "boar_tusk"}
	found := map[string]bool{}
	for _, r := range c.Recipes {
		if r.Named && !slices.ContainsFunc(r.Materials, func(m ItemStack) bool { return !slices.Contains(early, m.ItemID) }) {
			found[c.Items[r.ItemID].Equipment.WeaponID] = true
		}
	}
	for id := range c.Weapons {
		if !found[id] {
			t.Errorf("%s 沒有只用開頭素材的鑄劍配方", id)
		}
	}
}
