package storage

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/s9891326/swordspire/internal/storage/storagetest"
	"github.com/s9891326/swordspire/migrations"
)

func TestLoadMigrations(t *testing.T) {
	sql := &fstest.MapFile{Data: []byte("SELECT 1;")}
	tests := []struct {
		name    string
		files   fstest.MapFS
		wantErr string
	}{
		{"連續版本", fstest.MapFS{"0001_a.sql": sql, "0002_b.sql": sql}, ""},
		{"檔名不合規定", fstest.MapFS{"1_a.sql": sql}, "不符合"},
		{"版本跳號", fstest.MapFS{"0001_a.sql": sql, "0003_c.sql": sql}, "0002"},
		{"版本重複", fstest.MapFS{"0001_a.sql": sql, "0001_b.sql": sql}, "0002"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadMigrations(tt.files)
			if tt.wantErr == "" && err != nil {
				t.Fatalf("err = %v", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("err = %v，應提到 %q", err, tt.wantErr)
			}
		})
	}
}

func TestEmbeddedMigrations(t *testing.T) {
	list, err := loadMigrations(migrations.Files)
	if err != nil || len(list) == 0 {
		t.Fatalf("%d 個 migration，err = %v", len(list), err)
	}
}

// 改版前解鎖的起始層 6、11、16 轉為第 1 層第 11、21、31 關（WLD-11）。
func TestTowerProgressMigration(t *testing.T) {
	ctx := context.Background()
	url := storagetest.URL(t)
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	before := fstest.MapFS{}
	list, err := loadMigrations(migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if m.version < 12 {
			before[m.name] = &fstest.MapFile{Data: []byte(m.sql)}
		}
	}
	if err := s.Migrate(ctx, before); err != nil {
		t.Fatal(err)
	}
	want := map[int]int{1: 1, 6: 11, 11: 21, 16: 31} // 舊起始層 → 第 1 層的起始關
	for floor := range want {
		if _, err := s.pool.Exec(ctx, `WITH a AS (
			INSERT INTO accounts (username, password_hash) VALUES ($1, 'hash') RETURNING id)
			INSERT INTO characters (account_id, name, weapon_id, unlocked_floor) SELECT id, $1, 'rapier', $2 FROM a`,
			fmt.Sprintf("hero%d", floor), floor); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}
	for floor, stage := range want {
		var got []int
		if err := s.pool.QueryRow(ctx, `SELECT unlocked_stages FROM characters WHERE name = $1`, fmt.Sprintf("hero%d", floor)).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, []int{stage}) {
			t.Errorf("舊起始層 %d → %v，want [%d]", floor, got, stage)
		}
	}
}
