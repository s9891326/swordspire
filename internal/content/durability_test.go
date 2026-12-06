package content

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func TestProjectDurability(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	d := c.Rules.Durability
	if d.BasicWear != 1 || d.SkillWear != 2 || d.WarnPercent != 20 {
		t.Errorf("耐久規則 = %+v", d)
	}
	if d.SkillWearOf(Skill{}) != 2 || d.SkillWearOf(Skill{Wear: 5}) != 5 {
		t.Error("招式的 wear 應覆寫共通值")
	}
	if !d.Warn(19, 100) || d.Warn(20, 100) || d.Warn(5, 0) {
		t.Error("低於 20% 才警告，上限為 0 不警告")
	}
	fist := c.Rules.Fist
	if fist == nil || fist.BasicAttack.Multiplier != 0.8 || fist.BasicAttack.Windup != 3 || fist.DefenseChance.Parry != 0 || fist.DefenseChance.Dodge != 0.35 || fist.DefenseChance.Block != 0.15 {
		t.Errorf("拳頭 = %+v", fist)
	}
	// 每把主手武器都有耐久；越快的武器上限越高，鱗鋼 ×1.5、曜石 ×2。
	for id, it := range c.Items {
		if e := it.Equipment; e != nil && e.Slot == SlotMainHand && e.Durability < 1 {
			t.Errorf("%s 沒有耐久", id)
		}
	}
	iron, scale, obsidian := c.Items["iron_sword"].Equipment.Durability, c.Items["scale_sword"].Equipment.Durability, c.Items["obsidian_sword"].Equipment.Durability
	if scale != iron*3/2 || obsidian != iron*2 {
		t.Errorf("單手劍耐久 鐵 %d 鱗鋼 %d 曜石 %d", iron, scale, obsidian)
	}
	if dir, _ := c.Character.Enhance.Direction("sturdy"); dir.DurabilityPct != 10 || dir.Defense != 0 {
		t.Errorf("堅韌 = %+v", dir)
	}
}

func TestDurabilityRejected(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil || c == nil {
		t.Fatalf("Load: %v", err)
	}
	over := func(file, from, to string) fstest.MapFS {
		fsys := fstest.MapFS{}
		entries, _ := os.ReadDir("../../content")
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			files, _ := os.ReadDir("../../content/" + e.Name())
			for _, f := range files {
				data, _ := os.ReadFile("../../content/" + e.Name() + "/" + f.Name())
				text := string(data)
				if e.Name()+"/"+f.Name() == file {
					text = strings.Replace(text, from, to, 1)
				}
				fsys[e.Name()+"/"+f.Name()] = &fstest.MapFile{Data: []byte(text)}
			}
		}
		return fsys
	}
	for name, fsys := range map[string]fstest.MapFS{
		"主手武器缺少耐久": over("items/equipment.yaml", "weapon: sword_shield, durability: 1000,", "weapon: sword_shield,"),
		"防具不能有耐久":  over("items/equipment.yaml", "slot: body, ", "slot: body, durability: 5, "),
	} {
		if _, err := Load(fsys); err == nil {
			t.Errorf("%s：應回報錯誤", name)
		}
	}
}
