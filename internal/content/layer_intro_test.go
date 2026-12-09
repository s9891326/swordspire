package content

import (
	"os"
	"strings"
	"testing"
)

// 各層介紹提到的怪物名稱，必須是該層實際會出現的怪物（WLD-11）。
func TestLayerDescriptionMonsters(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for i, l := range c.Rules.Tower.Layers {
		inLayer := map[string]bool{}
		for _, group := range append(append([][]string{}, l.Monsters...), l.Bosses...) {
			for _, id := range group {
				inLayer[id] = true
			}
		}
		mentioned := 0
		for id, m := range c.Monsters {
			if m.Name == "" || !strings.Contains(l.Description, m.Name) {
				continue
			}
			mentioned++
			if !inLayer[id] {
				t.Errorf("第 %d 層介紹提到「%s」，但該層沒有這隻怪物", i+1, m.Name)
			}
		}
		for id := range inLayer {
			if m := c.Monsters[id]; !strings.Contains(l.Description, m.Name) && l.Description != "" && m.Name != "" && isBossOf(l, id) {
				t.Errorf("第 %d 層介紹沒有提到 BOSS「%s」", i+1, m.Name)
			}
		}
		if l.Description != "" && mentioned == 0 {
			t.Errorf("第 %d 層介紹沒有提到任何怪物", i+1)
		}
	}
}

func isBossOf(l Layer, id string) bool {
	for _, group := range l.Bosses {
		for _, b := range group {
			if b == id {
				return true
			}
		}
	}
	return false
}
