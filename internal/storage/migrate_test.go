package storage

import (
	"strings"
	"testing"
	"testing/fstest"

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
