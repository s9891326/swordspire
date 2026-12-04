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
	before := fstest.MapFS{}
	names, err := fs.Glob(migrations.Files, "00*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if name >= "0011" {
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
		WITH a AS (INSERT INTO accounts (username, password_hash) VALUES ('alice', 'x'), ('bob', 'x') RETURNING id, username)
		INSERT INTO characters (account_id, name, weapon_id, level, unspent_points)
		SELECT id, username, 'rapier', CASE username WHEN 'alice' THEN 1 ELSE 10 END, 2 FROM a`); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"alice": 2, "bob": 11} {
		var points int
		if err := conn.QueryRow(ctx, `SELECT unspent_points FROM characters WHERE name = $1`, name).Scan(&points); err != nil || points != want {
			t.Errorf("%s 屬性點 = %d, %v，want %d", name, points, err, want)
		}
	}
}
