package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func TestServeCatalog(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	g := New(c, newFakeAuth(), newFakeCharacters(c), Options{})
	t.Cleanup(g.Close)

	rec := httptest.NewRecorder()
	g.ServeCatalog(rec, httptest.NewRequest(http.MethodGet, "/api/battle/options", nil))

	var got catalog
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.TickMS != 100 {
		t.Errorf("tick_ms = %d，應為 100", got.TickMS)
	}
	if len(got.Weapons) != len(c.Weapons) || len(got.Styles) != len(c.Styles) {
		t.Fatalf("武器 %d、風格 %d，應為 %d、%d", len(got.Weapons), len(got.Styles), len(c.Weapons), len(c.Styles))
	}
	for _, w := range got.Weapons {
		if w.Name != c.Weapons[w.ID].Name || w.Name == "" {
			t.Errorf("武器 %q 名稱 = %q", w.ID, w.Name)
		}
		if w.Description == "" || w.FirstSkill == "" || w.Speed == "" || w.Defense == "" {
			t.Errorf("武器 %q 卡片資料不完整：%+v", w.ID, w)
		}
	}
}

func TestNewWeaponOption(t *testing.T) {
	c := &content.Content{Skills: map[string]content.Skill{"cut": {ID: "cut", Name: "斬擊"}}}
	tests := []struct {
		name             string
		windup, recovery int
		chance           content.DefenseChance
		speed, defense   string
	}{
		{"6 tick 算快", 3, 3, content.DefenseChance{Parry: 0.2, Dodge: 0.5}, "fast", "dodge"},
		{"7 tick 算中", 4, 3, content.DefenseChance{Parry: 0.4, Dodge: 0.2, Block: 0.3}, "medium", "parry"},
		{"10 tick 算中", 5, 5, content.DefenseChance{Block: 0.5}, "medium", "block"},
		{"11 tick 算慢", 6, 5, content.DefenseChance{Parry: 0.3, Dodge: 0.3, Block: 0.3}, "slow", "parry"},
		{"迴避與格擋同分取迴避", 2, 2, content.DefenseChance{Dodge: 0.4, Block: 0.4}, "fast", "dodge"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := content.Weapon{
				ID: "w", Name: "武器", Description: "說明", SkillIDs: []string{"cut"},
				BasicAttack:   content.BasicAttack{Windup: tt.windup, Recovery: tt.recovery},
				DefenseChance: tt.chance,
			}
			got := newWeaponOption(c, w)
			want := weaponOption{ID: "w", Name: "武器", Description: "說明", Speed: tt.speed, Defense: tt.defense, FirstSkill: "斬擊"}
			if got != want {
				t.Errorf("newWeaponOption = %+v，應為 %+v", got, want)
			}
		})
	}
}
