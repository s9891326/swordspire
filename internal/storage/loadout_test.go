package storage_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/storage/storagetest"
	"github.com/s9891326/swordspire/migrations"
)

func TestLoadoutAndRecord(t *testing.T) {
	ctx := context.Background()
	s := open(t, storagetest.URL(t))
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	a, err := s.CreateAccount(ctx, "alice", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateCharacter(ctx, a.ID, account.Character{Name: "Snow", WeaponID: "rapier", Level: 1}); err != nil {
		t.Fatal(err)
	}
	record := account.Record{Clears: 1, Wipes: 2, HighestFloor: 3, Damage: 4, Taken: 5, Parries: 6, Switches: 7}
	// 第二次覆蓋第一次的配置；空清單要能保存並讀回。
	for _, loadouts := range []map[string][]string{
		{"rapier": {"meteor_thrust", "triple_thrust"}},
		{"rapier": {}, "great_axe": {"cleave"}},
	} {
		if _, err := s.UpdateCharacter(ctx, a.ID, func(c *account.Character) error {
			c.Loadouts, c.Record = loadouts, record
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		got, err := s.Character(ctx, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Record != record || len(got.Loadouts) != len(loadouts) {
			t.Fatalf("角色 = %+v", got)
		}
		for weapon, want := range loadouts {
			saved, ok := got.Loadouts[weapon]
			if !ok || len(saved) != len(want) || (len(want) > 0 && !reflect.DeepEqual(saved, want)) {
				t.Errorf("%s 劍技欄 = %v（%v），want %v", weapon, saved, ok, want)
			}
		}
	}
}
