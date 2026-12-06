package storage_test

import (
	"bytes"
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"github.com/s9891326/swordspire/internal/storage/storagetest"
	"github.com/s9891326/swordspire/migrations"
)

func TestSecretKeepsFirstValue(t *testing.T) {
	ctx := context.Background()
	s := open(t, storagetest.URL(t))
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range [][]byte{[]byte("first"), []byte("second")} {
		got, err := s.Secret(ctx, "forge_salt", candidate)
		if err != nil || !bytes.Equal(got, []byte("first")) {
			t.Fatalf("Secret = %q, %v", got, err)
		}
	}
}

// 移除耐久的 migration 把已強化出的堅韌等級換成防禦。
func TestMigrateSturdyToDefense(t *testing.T) {
	ctx := context.Background()
	url := storagetest.URL(t)
	s := open(t, url)
	before := fstest.MapFS{}
	names, err := fs.Glob(migrations.Files, "000[1-9]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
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
		WITH a AS (INSERT INTO accounts (username, password_hash) VALUES ('alice', 'x') RETURNING id),
		c AS (INSERT INTO characters (account_id, name, weapon_id) SELECT id, 'Snow', 'rapier' FROM a RETURNING id)
		INSERT INTO character_equipment (character_id, item_id, attack, defense, strength, agility, enhance, durability, max_durability, enhance_path)
		SELECT c.id, v.item, 8, v.defense, 0, 0, v.enhance, 5, 10, v.path
		FROM c, (VALUES ('plain', 2, 0, ''), ('mixed', 1, 3, 'sturdy,sharp,sturdy')) AS v (item, defense, enhance, path)`); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	for item, want := range map[string]int{"plain": 2, "mixed": 3} {
		var defense int
		if err := conn.QueryRow(ctx, `SELECT defense FROM character_equipment WHERE item_id = $1`, item).Scan(&defense); err != nil || defense != want {
			t.Errorf("%s 防禦 = %d, %v，want %d", item, defense, err, want)
		}
	}
}

// 追加能力值的 migration 依已升的級數補發屬性點差額。
func TestMigrateAttributePoints(t *testing.T) {
	ctx := context.Background()
	url := storagetest.URL(t)
	s := open(t, url)
	if err := s.Migrate(ctx, migrationsBefore(t, "0011")); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, `
		WITH a AS (INSERT INTO accounts (username, password_hash) VALUES ('alice', 'x'), ('bob', 'x') RETURNING id, username)
		INSERT INTO characters (account_id, name, weapon_id, level, unspent_points)
		SELECT id, username, 'rapier', CASE username WHEN 'alice' THEN 1 ELSE 10 END, 2 FROM a`); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx, migrationsBefore(t, "0012")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"alice": 2, "bob": 11} {
		var points int
		if err := conn.QueryRow(ctx, `SELECT unspent_points FROM characters WHERE name = $1`, name).Scan(&points); err != nil || points != want {
			t.Errorf("%s 屬性點 = %d, %v，want %d", name, points, err, want)
		}
	}
}

// migrationsBefore 回傳編號小於 next 的 migration。
func migrationsBefore(t *testing.T, next string) fstest.MapFS {
	t.Helper()
	names, err := fs.Glob(migrations.Files, "00*.sql")
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{}
	for _, name := range names {
		if name >= next {
			continue
		}
		data, err := fs.ReadFile(migrations.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	return files
}

// 每級屬性點調降的 migration：未分配點數夠扣就只扣它，不夠時配點全部退回。
func TestMigrateFewerAttributePoints(t *testing.T) {
	ctx := context.Background()
	url := storagetest.URL(t)
	s := open(t, url)
	if err := s.Migrate(ctx, migrationsBefore(t, "0013")); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	// 兩個 10 級角色都得過 36 點：alice 還有 20 點未分配，bob 只剩 2 點。
	if _, err := conn.Exec(ctx, `
		WITH a AS (INSERT INTO accounts (username, password_hash) VALUES ('alice', 'x'), ('bob', 'x') RETURNING id, username)
		INSERT INTO characters (account_id, name, weapon_id, level, unspent_points, strength_points, luck_points)
		SELECT id, username, 'rapier', 10, CASE username WHEN 'alice' THEN 20 ELSE 2 END,
			CASE username WHEN 'alice' THEN 10 ELSE 28 END, 6 FROM a`); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][3]int{"alice": {11, 10, 6}, "bob": {27, 0, 0}} {
		var got [3]int
		err := conn.QueryRow(ctx, `SELECT unspent_points, strength_points, luck_points FROM characters WHERE name = $1`, name).
			Scan(&got[0], &got[1], &got[2])
		if err != nil || got != want {
			t.Errorf("%s 未分配、力量、幸運 = %v, %v，want %v", name, got, err, want)
		}
	}
}

// 武器耐久的 migration（CRF-10）：現有武器耐久全滿，堅韌的防禦加成換回耐久，其他裝備沒有耐久。
func TestMigrateWeaponDurability(t *testing.T) {
	ctx := context.Background()
	url := storagetest.URL(t)
	s := open(t, url)
	if err := s.Migrate(ctx, migrationsBefore(t, "0015")); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, `
		WITH a AS (INSERT INTO accounts (username, password_hash) VALUES ('alice', 'x') RETURNING id),
		c AS (INSERT INTO characters (account_id, name, weapon_id) SELECT id, 'Snow', 'rapier' FROM a RETURNING id)
		INSERT INTO character_equipment (character_id, item_id, attack, defense, strength, agility, enhance, enhance_path)
		SELECT c.id, v.item, 8, v.defense, 0, 0, v.enhance, v.path
		FROM c, (VALUES ('iron_rapier', 2, 3, 'sturdy,sharp,sturdy'), ('iron_sword', 0, 0, ''), ('leather_armor', 4, 0, '')) AS v (item, defense, enhance, path)`); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	type row struct{ durability, max, defense int }
	want := map[string]row{
		"iron_rapier":   {2160, 2160, 0}, // 1800 + 2 × 10%，兩級堅韌的防禦換回耐久
		"iron_sword":    {1000, 1000, 0},
		"leather_armor": {0, 0, 4},
	}
	for item, w := range want {
		var got row
		if err := conn.QueryRow(ctx, `SELECT durability, max_durability, defense FROM character_equipment WHERE item_id = $1`, item).
			Scan(&got.durability, &got.max, &got.defense); err != nil || got != w {
			t.Errorf("%s = %+v, %v，want %+v", item, got, err, w)
		}
	}
}
