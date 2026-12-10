package storage_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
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
				c.UnlockedStages = []int{51, 11}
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
		c.VitalityPoints, c.SpiritPoints, c.LuckPoints = 4, 5, 6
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
	// 寫入中途失敗（道具數量違反限制）時，已更新的欄位一併還原。
	if _, err := s.UpdateCharacter(ctx, alice, func(c *account.Character) error {
		c.Coins = 0
		c.Items["wolf_pelt"] = -1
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
		UnspentPoints: 1, StrengthPoints: 2, AgilityPoints: 3, VitalityPoints: 4, SpiritPoints: 5, LuckPoints: 6, Coins: 12 * writers, UnlockedStages: []int{51, 11},
		Proficiency: map[string]int{"rapier": 3 * writers},
		Items:       map[string]int{"wolf_pelt": writers},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("角色 = %+v，want %+v", got, want)
	}
}

func TestEquipment(t *testing.T) {
	ctx := context.Background()
	s := open(t, storagetest.URL(t))
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	a, err := s.CreateAccount(ctx, "alice", "hash")
	if err != nil {
		t.Fatal(err)
	}
	sword := account.Equipment{ItemID: "iron_sword", Slot: account.SlotMainHand, Attack: 8, Quality: 112}
	charm := account.Equipment{ItemID: "fang_charm", Slot: account.SlotAccessory1, Strength: 2}
	hero := account.Character{
		Name: "Snow", WeaponID: "sword_shield", Level: 1,
		Items: map[string]int{"healing_potion": 3}, Equipment: []account.Equipment{sword, charm},
	}
	if err := s.CreateCharacter(ctx, a.ID, hero); err != nil {
		t.Fatal(err)
	}
	if hero.Equipment[0].ID != 0 {
		t.Error("建立角色不應修改呼叫端的資料")
	}

	updated, err := s.UpdateCharacter(ctx, a.ID, func(c *account.Character) error {
		// 兩件交換欄位、換武器、用完道具、取得新裝備。
		c.Equipment[0].Slot, c.Equipment[1].Slot = account.SlotNone, account.SlotAccessory2
		c.Equipment[0].Enhance, c.Equipment[0].EnhanceSteps = 2, []string{"sharp", "swift"}
		c.Forging = 7
		c.Equipment = append(c.Equipment, account.Equipment{ItemID: "iron_rapier", Slot: account.SlotMainHand, Attack: 8, Name: "晨星", AttackPct: 100, StrengthPct: 70, AgilityPct: 140, ForgeRequest: "req-00000001", Maker: "桐生"})
		c.WeaponID = "rapier"
		c.Items["healing_potion"] = 0
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Character(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, updated) {
		t.Errorf("讀回 = %+v，want %+v", got, updated)
	}
	if got.WeaponID != "rapier" || len(got.Items) != 0 || len(got.Equipment) != 3 || got.Equipment[2].ID == 0 ||
		got.Equipment[0].Slot != account.SlotNone || got.Equipment[0].Enhance != 2 ||
		!slices.Equal(got.Equipment[0].EnhanceSteps, []string{"sharp", "swift"}) || got.Equipment[0].Quality != 112 ||
		got.Equipment[1].Quality != 100 || got.Equipment[2].Quality != 100 || got.Forging != 7 ||
		got.Equipment[1].Slot != account.SlotAccessory2 || got.Equipment[2].Name != "晨星" || got.Equipment[2].AgilityPct != 140 ||
		got.Equipment[2].ForgeRequest != "req-00000001" || got.Equipment[2].Maker != "桐生" || got.Equipment[0].Maker != "" {
		t.Errorf("角色 = %+v", got)
	}

	// 同一欄位放兩件違反唯一限制，整筆不保存。
	if _, err := s.UpdateCharacter(ctx, a.ID, func(c *account.Character) error {
		c.Equipment[0].Slot = account.SlotMainHand
		return nil
	}); err == nil {
		t.Error("同欄位兩件應回傳錯誤")
	}
	if after, err := s.Character(ctx, a.ID); err != nil || !reflect.DeepEqual(after, got) {
		t.Errorf("失敗後 = %+v, %v", after, err)
	}
}

func TestUpdateCharacterOnce(t *testing.T) {
	ctx := context.Background()
	s := open(t, storagetest.URL(t))
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	a, err := s.CreateAccount(ctx, "alice", "hash")
	if err != nil {
		t.Fatal(err)
	}
	sword := account.Equipment{ItemID: "iron_sword", Attack: 8}
	hero := account.Character{Name: "Snow", WeaponID: "sword_shield", Level: 1, Equipment: []account.Equipment{sword}}
	if err := s.CreateCharacter(ctx, a.ID, hero); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateCharacter(ctx, a.ID, func(c *account.Character) error { c.Coins = 100; return nil }); err != nil {
		t.Fatal(err)
	}
	pay := func(c *account.Character) error { c.Coins -= 30; return nil }

	// 同一個請求編號同時送出多次，只執行一次。
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if _, err := s.UpdateCharacterOnce(ctx, a.ID, "req-00000001", pay); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if c, err := s.Character(ctx, a.ID); err != nil || c.Coins != 70 {
		t.Fatalf("重送後 = %+v, %v", c, err)
	}

	// 失敗會連同請求編號一起回復，之後可以重試。
	boom := errors.New("boom")
	if _, err := s.UpdateCharacterOnce(ctx, a.ID, "req-00000002", func(*account.Character) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if c, err := s.UpdateCharacterOnce(ctx, a.ID, "req-00000002", pay); err != nil || c.Coins != 40 {
		t.Fatalf("重試 = %+v, %v", c, err)
	}

	// 從清單移除的裝備會被刪除（賣出）。
	c, err := s.UpdateCharacterOnce(ctx, a.ID, "req-00000003", func(c *account.Character) error {
		c.Equipment = nil
		return nil
	})
	if err != nil || len(c.Equipment) != 0 {
		t.Fatalf("賣出 = %+v, %v", c, err)
	}
	if got, err := s.Character(ctx, a.ID); err != nil || len(got.Equipment) != 0 {
		t.Fatalf("讀回 = %+v, %v", got, err)
	}
}
