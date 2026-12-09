package storage_test

import (
	"context"
	"testing"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/storage/storagetest"
	"github.com/s9891326/swordspire/migrations"
)

func TestLeaderboard(t *testing.T) {
	ctx := context.Background()
	s := open(t, storagetest.URL(t))
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, name := range []string{"Alice", "Bob", "Carol", "Dave"} {
		a, err := s.CreateAccount(ctx, name, "hash")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.CreateCharacter(ctx, a.ID, account.Character{Name: name, WeaponID: "rapier", Level: 3}); err != nil {
			t.Fatal(err)
		}
		ids[name] = a.ID
	}
	bare, err := s.CreateAccount(ctx, "nobody", "hash")
	if err != nil {
		t.Fatal(err)
	}
	member := func(name, weapon string) account.RunMember {
		return account.RunMember{AccountID: ids[name], Name: name, Weapon: weapon, WeaponKind: "細劍"}
	}
	runs := []account.TowerRun{
		// Alice 與 Bob 組隊到第 12 關全滅；之後 Alice 單人只到第 5 關。
		{StartFloor: 1, BestFloor: 12, EndFloor: 13, Wiped: true, Members: []account.RunMember{member("Alice", "赤紋細劍"), member("Bob", "拳頭")}},
		{StartFloor: 1, BestFloor: 5, EndFloor: 5, Members: []account.RunMember{member("Alice", "細劍")}},
		// Carol 較晚也到第 12 關，排在 Alice、Bob 之後。
		{StartFloor: 11, BestFloor: 12, EndFloor: 12, Members: []account.RunMember{member("Carol", "細劍")}},
		{StartFloor: 101, BestFloor: 130, EndFloor: 130, Members: []account.RunMember{member("Dave", "黑曜細劍")}},
		// 沒有角色的帳號略過；一個隊員都沒有的趟次不保存。
		{StartFloor: 1, BestFloor: 99, EndFloor: 99, Members: []account.RunMember{{AccountID: bare.ID, Name: "x", Weapon: "y"}}},
	}
	for _, run := range runs {
		if err := s.SaveRun(ctx, run); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.Leaderboard(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	wantNames := []string{"Dave", "Alice", "Bob", "Carol"}
	if len(got) != len(wantNames) {
		t.Fatalf("排行 = %+v", got)
	}
	for i, name := range wantNames {
		if got[i].Name != name || got[i].AccountID != ids[name] || got[i].Level != 3 {
			t.Errorf("第 %d 名 = %+v，want %s", i+1, got[i], name)
		}
	}
	alice := got[1]
	if alice.Run.BestFloor != 12 || alice.Run.EndFloor != 13 || !alice.Run.Wiped || len(alice.Run.Members) != 2 ||
		alice.Run.Members[0].Weapon != "赤紋細劍" || alice.Run.Members[1].Name != "Bob" || alice.Run.Members[1].Weapon != "拳頭" {
		t.Errorf("Alice 的最佳一趟 = %+v", alice.Run)
	}
	if top, err := s.Leaderboard(ctx, 2); err != nil || len(top) != 2 || top[1].Name != "Alice" {
		t.Errorf("前 2 名 = %+v, %v", top, err)
	}
}
