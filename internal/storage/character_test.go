package storage_test

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/storage/storagetest"
	"github.com/s9891326/swordspire/migrations"
)

func TestCharacters(t *testing.T) {
	ctx := context.Background()
	url := storagetest.URL(t)
	s := open(t, url)
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, name := range []string{"alice", "bob"} {
		a, err := s.CreateAccount(ctx, name, "hash")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	alice, bob := ids[0], ids[1]
	hero := account.Character{Name: "Snow", WeaponID: "rapier", Level: 1}

	if _, err := s.Character(ctx, alice); !errors.Is(err, account.ErrNoCharacter) {
		t.Fatalf("建立前 = %v", err)
	}
	noChange := func(*account.Character) error { return nil }
	if _, err := s.UpdateCharacter(ctx, alice, noChange); !errors.Is(err, account.ErrNoCharacter) {
		t.Fatalf("建立前更新 = %v", err)
	}
	if err := s.CreateCharacter(ctx, alice, hero); err != nil {
		t.Fatal(err)
	}
	other := account.Character{Name: "Rain", WeaponID: "rapier", Level: 1}
	if err := s.CreateCharacter(ctx, alice, other); !errors.Is(err, account.ErrCharacterExists) {
		t.Errorf("同帳號第二名角色 = %v", err)
	}
	if err := s.CreateCharacter(ctx, alice, hero); !errors.Is(err, account.ErrCharacterExists) {
		t.Errorf("重送建立 = %v", err)
	}
	same := account.Character{Name: "sNOW", WeaponID: "rapier", Level: 1}
	if err := s.CreateCharacter(ctx, bob, same); !errors.Is(err, account.ErrNameTaken) {
		t.Errorf("重名（大小寫不同）= %v", err)
	}

	// 同時結算不可互相覆蓋。
	const writers = 8
	var wg sync.WaitGroup
	for range writers {
		wg.Go(func() {
			_, err := s.UpdateCharacter(ctx, alice, func(c *account.Character) error {
				c.Exp += 10
				c.Coins += 12
				c.Proficiency["rapier"] += 3
				c.Items["wolf_pelt"]++
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if _, err := s.UpdateCharacter(ctx, alice, func(c *account.Character) error {
		c.Level, c.UnspentPoints, c.StrengthPoints, c.AgilityPoints = 3, 1, 2, 3
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// change 失敗時整筆不保存。
	failed := errors.New("拒絕")
	if _, err := s.UpdateCharacter(ctx, alice, func(c *account.Character) error {
		c.Coins = 0
		c.Items["wolf_fang"] = 5
		return failed
	}); !errors.Is(err, failed) {
		t.Errorf("err = %v", err)
	}
	// 寫入中途失敗（素材數量違反限制）時，已更新的欄位一併還原。
	if _, err := s.UpdateCharacter(ctx, alice, func(c *account.Character) error {
		c.Coins = 0
		c.Items["wolf_pelt"] = 0
		return nil
	}); err == nil {
		t.Error("違反限制應回傳錯誤")
	}

	// 重新開啟連線後狀態完整保留。
	reopened := open(t, url)
	got, err := reopened.Character(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	want := account.Character{
		Name: "Snow", WeaponID: "rapier", Level: 3, Exp: 10 * writers,
		UnspentPoints: 1, StrengthPoints: 2, AgilityPoints: 3, Coins: 12 * writers,
		Proficiency: map[string]int{"rapier": 3 * writers},
		Items:       map[string]int{"wolf_pelt": writers},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("角色 = %+v，want %+v", got, want)
	}
}
