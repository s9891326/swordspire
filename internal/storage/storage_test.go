package storage_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/storage"
	"github.com/s9891326/swordspire/internal/storage/storagetest"
	"github.com/s9891326/swordspire/migrations"
)

func open(t *testing.T, url string) *storage.Store {
	t.Helper()
	s, err := storage.Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestMigrate(t *testing.T) {
	ctx := context.Background()
	s := open(t, storagetest.URL(t))
	first := &fstest.MapFile{Data: []byte("CREATE TABLE a (id int);\nCREATE TABLE b (id int);\n")}
	crlf := &fstest.MapFile{Data: []byte("CREATE TABLE a (id int);\r\nCREATE TABLE b (id int);\r\n")}
	second := &fstest.MapFile{Data: []byte("CREATE TABLE c (id int);\n")}
	bad := &fstest.MapFile{Data: []byte("nonsense")}

	// 各步驟依序作用在同一個資料庫上。
	steps := []struct {
		name    string
		files   fs.FS
		wantErr string
	}{
		{"第一次套用", fstest.MapFS{"0001_a.sql": first}, ""},
		{"重複執行不重做", fstest.MapFS{"0001_a.sql": first}, ""},
		{"換行字元不同不算修改", fstest.MapFS{"0001_a.sql": crlf}, ""},
		{"已套用的檔案被改過", fstest.MapFS{"0001_a.sql": second}, "被修改過"},
		{"失敗的版本整批不套用", fstest.MapFS{"0001_a.sql": first, "0002_c.sql": second, "0003_bad.sql": bad}, "0003_bad.sql"},
		{"修正後可以升級", fstest.MapFS{"0001_a.sql": first, "0002_c.sql": second}, ""},
		{"資料庫版本比程式新", fstest.MapFS{"0001_a.sql": first}, "比程式支援的"},
	}
	for _, step := range steps {
		err := s.Migrate(ctx, step.files)
		switch {
		case step.wantErr == "" && err != nil:
			t.Fatalf("%s: %v", step.name, err)
		case step.wantErr != "" && (err == nil || !strings.Contains(err.Error(), step.wantErr)):
			t.Fatalf("%s: err = %v，應提到 %s", step.name, err, step.wantErr)
		}
	}
}

func TestMigrateConcurrently(t *testing.T) {
	url := storagetest.URL(t)
	errs := make(chan error, 4)
	for range cap(errs) {
		s := open(t, url)
		go func() { errs <- s.Migrate(context.Background(), migrations.Files) }()
	}
	for range cap(errs) {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}

func TestAccountsAndSessions(t *testing.T) {
	ctx := context.Background()
	s := open(t, storagetest.URL(t))
	if err := s.Migrate(ctx, migrations.Files); err != nil {
		t.Fatal(err)
	}

	created, err := s.CreateAccount(ctx, "alice", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(ctx, "alice", "other"); !errors.Is(err, account.ErrUsernameTaken) {
		t.Fatalf("重複名稱 err = %v", err)
	}
	got, hash, err := s.Credentials(ctx, "alice")
	if err != nil || got != created || hash != "hash" {
		t.Fatalf("Credentials = %+v %q %v", got, hash, err)
	}
	if _, _, err := s.Credentials(ctx, "bob"); !errors.Is(err, account.ErrNotFound) {
		t.Fatalf("不存在的帳號 err = %v", err)
	}

	now := time.Now()
	token := []byte("token-1")
	if err := s.CreateSession(ctx, token, created.ID, now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		token []byte
		at    time.Time
		want  error
	}{
		{"有效", token, now, nil},
		{"到期", token, now.Add(2 * time.Hour), account.ErrNotFound},
		{"不存在", []byte("nope"), now, account.ErrNotFound},
	}
	for _, tt := range tests {
		got, err := s.SessionAccount(ctx, tt.token, tt.at)
		if !errors.Is(err, tt.want) || (tt.want == nil && got != created) {
			t.Errorf("%s: %+v %v", tt.name, got, err)
		}
	}

	// 建立新 session 時清掉過期的。
	later := now.Add(2 * time.Hour)
	if err := s.CreateSession(ctx, []byte("token-2"), created.ID, later, later.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionAccount(ctx, token, now); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("過期 session 應被清除: %v", err)
	}
	if err := s.DeleteSession(ctx, []byte("token-2")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionAccount(ctx, []byte("token-2"), later); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("刪除後 err = %v", err)
	}
}
