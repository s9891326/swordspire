package account

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestSetLoadout(t *testing.T) {
	ctx := context.Background()
	s, _, c := newCharacters(t)
	if _, err := s.Create(ctx, 1, "小雪", "rapier"); err != nil {
		t.Fatal(err)
	}
	skills := c.Weapons["rapier"].SkillIDs
	// 熟練度 20：解鎖前兩招。
	if _, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Proficiency: 20}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		slots  int
		choose []string
		want   []string // nil 且 reject 為 false 代表只用普通攻擊
		reject bool
	}{
		{"依武器清單順序保存", 4, []string{skills[1], skills[0]}, skills[:2], false},
		{"只放一招", 4, skills[1:2], skills[1:2], false},
		{"清空", 4, []string{}, nil, false},
		{"超過欄位數", 1, skills[:2], nil, true},
		{"超過四招", 4, append(slices.Clone(skills), skills[0]), nil, true},
		{"尚未解鎖", 4, skills[2:3], nil, true},
		{"其他武器的劍技", 4, c.Weapons["great_axe"].SkillIDs[:1], nil, true},
		{"重複", 4, []string{skills[0], skills[0]}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c.Character.SkillSlots = tt.slots
			before, err := s.Get(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.SetLoadout(ctx, 1, tt.choose)
			var input *InputError
			if tt.reject != errors.As(err, &input) || (!tt.reject && err != nil) {
				t.Fatalf("SetLoadout = %v，reject = %v", err, tt.reject)
			}
			after, err := s.Get(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			want := tt.want
			if tt.reject {
				want = before.SkillIDs
			}
			if !slices.Equal(after.SkillIDs, want) {
				t.Errorf("出戰劍技 = %v，want %v", after.SkillIDs, want)
			}
		})
	}
}

// 沒有配置時使用已解鎖的前幾招；配置過後新解鎖的劍技不自動放入。
func TestLoadoutDefault(t *testing.T) {
	ctx := context.Background()
	s, _, c := newCharacters(t)
	if _, err := s.Create(ctx, 1, "小雪", "rapier"); err != nil {
		t.Fatal(err)
	}
	skills := c.Weapons["rapier"].SkillIDs
	learn := func(n int) []string {
		t.Helper()
		if _, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Proficiency: n}); err != nil {
			t.Fatal(err)
		}
		sheet, err := s.Get(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		return sheet.SkillIDs
	}
	c.Character.SkillSlots = 2
	if got := learn(140); !slices.Equal(got, skills[:2]) {
		t.Errorf("預設 = %v，want %v", got, skills[:2])
	}
	c.Character.SkillSlots = 4
	if _, err := s.SetLoadout(ctx, 1, skills[:1]); err != nil {
		t.Fatal(err)
	}
	if got := learn(1); !slices.Equal(got, skills[:1]) {
		t.Errorf("配置後 = %v，want %v", got, skills[:1])
	}
}

func TestSettleRecord(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newCharacters(t)
	if _, err := s.Create(ctx, 1, "小雪", "rapier"); err != nil {
		t.Fatal(err)
	}
	for _, r := range []Record{
		{Clears: 1, HighestFloor: 3, Damage: 100, Taken: 20, Parries: 2, Switches: 1},
		{Wipes: 1, Damage: 5, Taken: 200},
		{Clears: 1, HighestFloor: 1},
	} {
		if _, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Record: r}); err != nil {
			t.Fatal(err)
		}
	}
	sheet, err := s.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := Record{Clears: 2, Wipes: 1, HighestFloor: 3, Damage: 105, Taken: 220, Parries: 2, Switches: 1}
	if sheet.Record != want {
		t.Errorf("紀錄 = %+v，want %+v", sheet.Record, want)
	}
}
