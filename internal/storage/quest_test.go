package storage_test

import (
	"context"
	"maps"
	"testing"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/storage/storagetest"
	"github.com/s9891326/swordspire/migrations"
)

func TestQuestProgress(t *testing.T) {
	ctx := context.Background()
	s := open(t, storagetest.URL(t))
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	a, err := s.CreateAccount(ctx, "quester", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateCharacter(ctx, a.ID, account.Character{Name: "小雪", WeaponID: "rapier", Level: 1}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 3} {
		if _, err := s.UpdateCharacter(ctx, a.ID, func(c *account.Character) error {
			c.Counters = map[string]int{"kill:gray_wolf": n}
			c.Quests = map[string]bool{"guide_first_battle": true}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Character(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got.Counters, map[string]int{"kill:gray_wolf": 3}) || !maps.Equal(got.Quests, map[string]bool{"guide_first_battle": true}) {
		t.Errorf("任務進度 = %v %v", got.Counters, got.Quests)
	}
}
