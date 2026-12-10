package storage_test

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/storage/storagetest"
	"github.com/s9891326/swordspire/migrations"
)

// 首殺紀錄只留第一支隊伍，稱號保存後在排行榜與首殺榜帶出（WLD-08）。
func TestFirstClear(t *testing.T) {
	ctx := context.Background()
	s := open(t, storagetest.URL(t))
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, name := range []string{"Alice", "Bob"} {
		a, err := s.CreateAccount(ctx, name, "hash")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.CreateCharacter(ctx, a.ID, account.Character{Name: name, WeaponID: "rapier", Level: 1}); err != nil {
			t.Fatal(err)
		}
		ids[name] = a.ID
	}
	member := func(name string) account.RunMember {
		return account.RunMember{AccountID: ids[name], Name: name, Weapon: "細劍", WeaponKind: "細劍"}
	}
	if _, err := s.UpdateCharacter(ctx, ids["Bob"], func(c *account.Character) error {
		c.Title = "first_blood"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if c, err := s.Character(ctx, ids["Bob"]); err != nil || c.Title != "first_blood" {
		t.Fatalf("稱號 = %q, %v", c.Title, err)
	}

	// 沒有任何角色的隊伍不佔掉首殺。
	if first, err := s.SaveFirstClear(ctx, 10, []account.RunMember{{AccountID: -1, Name: "x"}}); err != nil || first {
		t.Fatalf("沒有角色 = %v, %v", first, err)
	}
	for _, tt := range []struct {
		floor   int
		members []account.RunMember
		first   bool
	}{
		{10, []account.RunMember{member("Alice"), member("Bob")}, true},
		{10, []account.RunMember{member("Bob")}, false},
		{20, []account.RunMember{member("Bob")}, true},
	} {
		first, err := s.SaveFirstClear(ctx, tt.floor, tt.members)
		if err != nil || first != tt.first {
			t.Fatalf("SaveFirstClear(%d) = %v, %v，want %v", tt.floor, first, err, tt.first)
		}
	}
	got, err := s.FirstClears(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Floor != 20 || got[1].Floor != 10 || len(got[1].Members) != 2 ||
		got[1].Members[0].Name != "Alice" || got[1].Members[1].Title != "first_blood" || got[1].ClearedAt.IsZero() {
		t.Errorf("首殺紀錄 = %+v", got)
	}

	if err := s.SaveRun(ctx, account.TowerRun{StartFloor: 1, BestFloor: 3, EndFloor: 3, Members: []account.RunMember{member("Bob")}}); err != nil {
		t.Fatal(err)
	}
	ranks, err := s.Leaderboard(ctx, 10)
	if err != nil || len(ranks) != 1 || ranks[0].Title != "first_blood" || ranks[0].Run.Members[0].Title != "first_blood" {
		t.Errorf("排行 = %+v, %v", ranks, err)
	}
}

// 升級時用既有爬塔紀錄回填首殺榜：每個 BOSS 關取最早結束、且確實打過該關的那一趟。
func TestFirstClearBackfill(t *testing.T) {
	ctx := context.Background()
	url := storagetest.URL(t)
	s := open(t, url)
	before := fstest.MapFS{}
	names, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if name >= "0018" {
			continue
		}
		data, err := fs.ReadFile(migrations.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		before[name] = &fstest.MapFile{Data: data}
	}
	if err := s.Migrate(ctx, before); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, `
		INSERT INTO accounts (username, password_hash) VALUES ('alice', 'h'), ('bob', 'h');
		INSERT INTO characters (account_id, name, weapon_id, level) SELECT id, username, 'rapier', 1 FROM accounts;
		INSERT INTO tower_runs (start_floor, best_floor, end_floor, wiped, ended_at) VALUES
			(1, 25, 25, false, '2026-01-02'), -- alice：第 10、20 關
			(11, 30, 30, false, '2026-01-01'); -- bob：較早，但從第 11 關出發，只算第 20、30 關
		INSERT INTO tower_run_members (run_id, seat, character_id, name, weapon, weapon_kind)
		SELECT r.id, 0, c.id, c.name, 'w', 'k' FROM tower_runs r
		JOIN characters c ON c.name = CASE WHEN r.start_floor = 1 THEN 'alice' ELSE 'bob' END;`); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	got, err := s.FirstClears(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{10: "alice", 20: "bob", 30: "bob"}
	if len(got) != len(want) {
		t.Fatalf("回填 = %+v", got)
	}
	for _, f := range got {
		if len(f.Members) != 1 || f.Members[0].Name != want[f.Floor] {
			t.Errorf("第 %d 關 = %+v，want %s", f.Floor, f.Members, want[f.Floor])
		}
	}
}
