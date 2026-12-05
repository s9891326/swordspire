package storage_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/storage/storagetest"
	"github.com/s9891326/swordspire/migrations"
)

func TestFriendships(t *testing.T) {
	ctx := context.Background()
	s := open(t, storagetest.URL(t))
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, name := range []string{"Alice", "Bob", "Carol"} {
		a, err := s.CreateAccount(ctx, name, "hash")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.CreateCharacter(ctx, a.ID, account.Character{Name: name, WeaponID: "rapier", Level: 2}); err != nil {
			t.Fatal(err)
		}
		ids[name] = a.ID
	}
	bare, err := s.CreateAccount(ctx, "nobody", "hash")
	if err != nil {
		t.Fatal(err)
	}
	friends := account.NewFriends(s)

	wantState := func(of, other string, want account.LinkState) {
		t.Helper()
		list, err := friends.List(ctx, ids[of])
		if err != nil {
			t.Fatal(err)
		}
		got := account.LinkNone
		for _, e := range list {
			if e.Name == other {
				got = e.State
				if e.AccountID != ids[other] || e.Level != 2 || e.WeaponID != "rapier" {
					t.Errorf("%s 的清單 = %+v", of, e)
				}
			}
		}
		if got != want {
			t.Errorf("%s 對 %s = %v，want %v", of, other, got, want)
		}
	}

	if _, err := friends.List(ctx, bare.ID); !errors.Is(err, account.ErrNoCharacter) {
		t.Errorf("沒有角色 err = %v", err)
	}
	if _, err := friends.Request(ctx, ids["Alice"], "沒有人"); !errors.Is(err, account.ErrFriendNotFound) {
		t.Errorf("找不到 err = %v", err)
	}
	if _, err := friends.Request(ctx, ids["Alice"], "alice"); !errors.Is(err, account.ErrFriendSelf) {
		t.Errorf("加自己 err = %v", err)
	}

	// 名稱不分大小寫。
	if other, err := friends.Request(ctx, ids["Alice"], "BOB"); err != nil || other != ids["Bob"] {
		t.Fatalf("送出 = %d %v", other, err)
	}
	wantState("Alice", "Bob", account.LinkOutgoing)
	wantState("Bob", "Alice", account.LinkIncoming)
	if _, err := friends.Accept(ctx, ids["Bob"], "Alice"); err != nil {
		t.Fatal(err)
	}
	wantState("Alice", "Bob", account.LinkFriends)
	wantState("Bob", "Alice", account.LinkFriends)
	wantState("Carol", "Alice", account.LinkNone)
	if _, err := friends.Remove(ctx, ids["Bob"], "Alice"); err != nil {
		t.Fatal(err)
	}
	wantState("Alice", "Bob", account.LinkNone)

	// 雙方同時送出邀請：只留一列關係，結果是好友。
	var wg sync.WaitGroup
	for from, to := range map[string]string{"Alice": "Carol", "Carol": "Alice"} {
		wg.Go(func() {
			if _, err := friends.Request(ctx, ids[from], to); err != nil {
				t.Errorf("%s 送出: %v", from, err)
			}
		})
	}
	wg.Wait()
	wantState("Alice", "Carol", account.LinkFriends)
	wantState("Carol", "Alice", account.LinkFriends)
}
