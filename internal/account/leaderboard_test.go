package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type runStore struct {
	saved   []TowerRun
	entries []RankEntry
	limit   int
	err     error
	clears  []FirstClear
}

func (s *runStore) SaveRun(_ context.Context, run TowerRun) error {
	s.saved = append(s.saved, run)
	return s.err
}

func (s *runStore) Leaderboard(_ context.Context, limit int) ([]RankEntry, error) {
	s.limit = limit
	return s.entries, s.err
}

func TestLeaderboardRecord(t *testing.T) {
	member := []RunMember{{AccountID: 1, Name: "艾琳", Weapon: "細劍", WeaponKind: "細劍"}}
	tests := []struct {
		name string
		run  TowerRun
		want *TowerRun // nil 代表不保存
	}{
		{"回城", TowerRun{StartFloor: 1, BestFloor: 12, EndFloor: 12, Members: member},
			&TowerRun{StartFloor: 1, BestFloor: 12, EndFloor: 12, Members: member}},
		{"全滅保留倒下的關", TowerRun{StartFloor: 11, BestFloor: 14, EndFloor: 15, Wiped: true, Members: member},
			&TowerRun{StartFloor: 11, BestFloor: 14, EndFloor: 15, Wiped: true, Members: member}},
		{"回城的結束關是最高關", TowerRun{StartFloor: 1, BestFloor: 3, EndFloor: 4, Members: member},
			&TowerRun{StartFloor: 1, BestFloor: 3, EndFloor: 3, Members: member}},
		{"全滅缺結束關時用最高關", TowerRun{StartFloor: 1, BestFloor: 3, Wiped: true, Members: member},
			&TowerRun{StartFloor: 1, BestFloor: 3, EndFloor: 3, Wiped: true, Members: member}},
		{"一關都沒通過", TowerRun{StartFloor: 1, EndFloor: 1, Wiped: true, Members: member}, nil},
		{"沒有隊員", TowerRun{StartFloor: 1, BestFloor: 2, EndFloor: 2}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &runStore{}
			if err := NewLeaderboard(store).Record(context.Background(), tt.run); err != nil {
				t.Fatal(err)
			}
			if tt.want == nil {
				if len(store.saved) != 0 {
					t.Fatalf("保存了 %+v", store.saved)
				}
				return
			}
			if len(store.saved) != 1 {
				t.Fatalf("保存 %d 次，want 1", len(store.saved))
			}
			got := store.saved[0]
			if got.StartFloor != tt.want.StartFloor || got.BestFloor != tt.want.BestFloor ||
				got.EndFloor != tt.want.EndFloor || got.Wiped != tt.want.Wiped || len(got.Members) != len(tt.want.Members) {
				t.Errorf("保存 = %+v，want %+v", got, *tt.want)
			}
		})
	}

	failing := &runStore{err: errors.New("db down")}
	if err := NewLeaderboard(failing).Record(context.Background(), TowerRun{BestFloor: 1, Members: member}); err == nil {
		t.Error("保存失敗時應回傳錯誤")
	}
}

func TestLeaderboardHandler(t *testing.T) {
	ended := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	accounts := NewService(newMemStore(), Options{Hash: cheap})
	ctx := context.Background()
	if _, err := accounts.Register(ctx, "alice", "password-1"); err != nil {
		t.Fatal(err)
	}
	token, self, err := accounts.Login(ctx, "alice", "password-1")
	if err != nil {
		t.Fatal(err)
	}
	store := &runStore{entries: []RankEntry{
		{AccountID: 99, Name: "布蘭", Level: 30, EndedAt: ended, Run: TowerRun{StartFloor: 101, BestFloor: 120, EndFloor: 121, Wiped: true,
			Members: []RunMember{{AccountID: 99, Name: "布蘭", Weapon: "黑曜雙手斧", WeaponKind: "雙手斧"}, {AccountID: self.ID, Name: "艾琳", Weapon: "拳頭"}}}},
		{AccountID: self.ID, Name: "艾琳", Level: 25, EndedAt: ended, Run: TowerRun{StartFloor: 1, BestFloor: 50, EndFloor: 50,
			Members: []RunMember{{AccountID: self.ID, Name: "艾琳", Weapon: "赤紋細劍", WeaponKind: "細劍"}}}},
	}}
	h := NewHandler(accounts, HandlerOptions{Leaderboard: NewLeaderboard(store)})

	get := func(token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/leaderboard", nil)
		if token != "" {
			r.AddCookie(&http.Cookie{Name: CookieName, Value: token})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := get(""); w.Code != http.StatusUnauthorized {
		t.Fatalf("未登入 = %d，want 401", w.Code)
	}
	w := get(token)
	if w.Code != http.StatusOK {
		t.Fatalf("狀態 = %d：%s", w.Code, w.Body)
	}
	var body leaderboardBody
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if store.limit != LeaderboardSize {
		t.Errorf("查詢上限 = %d，want %d", store.limit, LeaderboardSize)
	}
	if len(body.Entries) != 2 {
		t.Fatalf("列數 = %d", len(body.Entries))
	}
	first, second := body.Entries[0], body.Entries[1]
	if first.Rank != 1 || first.Self || first.Floor != 120 || first.EndFloor != 121 || !first.Wiped || first.Level != 30 ||
		len(first.Members) != 2 || first.Members[0].WeaponKind != "雙手斧" || first.Members[1].Weapon != "拳頭" || !first.EndedAt.Equal(ended) {
		t.Errorf("第一名 = %+v", first)
	}
	if second.Rank != 2 || !second.Self || second.Wiped || second.Members[0].Weapon != "赤紋細劍" {
		t.Errorf("第二名 = %+v", second)
	}
}

func (s *runStore) SaveFirstClear(_ context.Context, floor int, members []RunMember) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	for _, f := range s.clears {
		if f.Floor == floor {
			return false, nil
		}
	}
	s.clears = append(s.clears, FirstClear{Floor: floor, Members: members})
	return true, nil
}

func (s *runStore) FirstClears(context.Context) ([]FirstClear, error) { return s.clears, s.err }

// 首殺紀錄只留第一支隊伍，稱號以文字回傳（WLD-08）。
func TestFirstClears(t *testing.T) {
	ctx := context.Background()
	characters, _, c := newCharacters(t)
	accounts := NewService(newMemStore(), Options{Hash: cheap})
	if _, err := accounts.Register(ctx, "alice", "password-1"); err != nil {
		t.Fatal(err)
	}
	token, self, err := accounts.Login(ctx, "alice", "password-1")
	if err != nil {
		t.Fatal(err)
	}
	store := &runStore{}
	board := NewLeaderboard(store)
	for _, members := range [][]RunMember{
		{{AccountID: self.ID, Name: "艾琳", Weapon: "細劍", Title: "king_slayer"}},
		{{AccountID: 99, Name: "布蘭", Weapon: "雙手斧"}},
	} {
		if err := board.RecordFirstClear(ctx, 10, members); err != nil {
			t.Fatal(err)
		}
	}
	if err := board.RecordFirstClear(ctx, 20, nil); err != nil {
		t.Fatal(err)
	}

	r := httptest.NewRequest("GET", "/api/leaderboard", nil)
	r.AddCookie(&http.Cookie{Name: CookieName, Value: token})
	w := httptest.NewRecorder()
	NewHandler(accounts, HandlerOptions{Characters: characters, Leaderboard: board}).ServeHTTP(w, r)
	var body leaderboardBody
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.FirstClears) != 1 {
		t.Fatalf("首殺紀錄 = %+v，want 1 筆", body.FirstClears)
	}
	got := body.FirstClears[0]
	want := c.Title("king_slayer")
	if got.Floor != 10 || !got.Self || len(got.Members) != 1 || got.Members[0].Name != "艾琳" || want == "" || got.Members[0].Title != want {
		t.Errorf("首殺紀錄 = %+v", got)
	}

	if err := NewLeaderboard(&runStore{err: errors.New("db down")}).RecordFirstClear(ctx, 10, []RunMember{{AccountID: 1}}); err == nil {
		t.Error("保存失敗時應回傳錯誤")
	}
}
