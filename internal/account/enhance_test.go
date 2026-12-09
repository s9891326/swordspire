package account

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// mainHandID 回傳角色主手武器的實例編號。
func mainHandID(t *testing.T, store memCharacters) int64 {
	t.Helper()
	for _, e := range store[1].Equipment {
		if e.Slot == SlotMainHand {
			return e.ID
		}
	}
	t.Fatal("沒有主手武器")
	return 0
}

func findMainHand(c Character) Equipment {
	for _, e := range c.Equipment {
		if e.Slot == SlotMainHand {
			return e
		}
	}
	return Equipment{}
}

func TestEnhanceSuccessAndFailure(t *testing.T) {
	ctx := context.Background()
	// 細劍：攻擊 8。+1 成功率 100%、+2 為 95%，沉重再 −10%。
	s, store, roller := newCrafter(t, 1000, map[string]int{"beetle_shell": 4}, 0)
	id := mainHandID(t, store)

	sheet, res, err := s.Enhance(ctx, 1, "req-00000001", id, "sharp", 0)
	if err != nil || res == nil || !res.Success || res.Level != 1 || res.Rate != 1 {
		t.Fatalf("+1: %+v, %v", res, err)
	}
	w := findMainHand(sheet.Character)
	if w.Attack != 10 || w.Enhance != 1 || sheet.Coins != 970 || !slices.Equal(w.EnhanceSteps, []string{"sharp"}) {
		t.Fatalf("+1 後 = %+v 晶幣 %d", w, sheet.Coins)
	}
	if sheet.Stats.Attack != 10 {
		t.Errorf("角色攻擊 = %d，應含強化加成", sheet.Stats.Attack)
	}

	// 沉重 +2：成功率 0.95 − 0.1 = 0.85；抽 9999 失敗。
	roller.value = 9999
	sheet, res, err = s.Enhance(ctx, 1, "req-00000002", id, "heavy", 0)
	if err != nil || res.Success || res.Level != 0 || res.Rate != 0.85 {
		t.Fatalf("+2 失敗: %+v, %v", res, err)
	}
	w = findMainHand(sheet.Character)
	if w.Attack != 8 || w.Enhance != 0 || len(w.EnhanceSteps) != 0 || sheet.Coins != 930 {
		t.Fatalf("失敗後 = %+v 晶幣 %d，應降回 +0 並還原加成、仍扣晶幣", w, sheet.Coins)
	}
	if got := roller.asked[len(roller.asked)-1]; got != 10000 {
		t.Errorf("亂數範圍 = %d", got)
	}
}

func TestEnhanceFailureRevertsLastStepOnly(t *testing.T) {
	ctx := context.Background()
	s, store, roller := newCrafter(t, 5000, nil, 0)
	id := mainHandID(t, store)
	for i, dir := range []string{"sharp", "swift", "sturdy"} {
		if _, res, err := s.Enhance(ctx, 1, "req-0000000"+strconv.Itoa(i+1), id, dir, 0); err != nil || !res.Success {
			t.Fatalf("%s: %+v, %v", dir, res, err)
		}
	}
	before := findMainHand(store[1])
	// 堅韌：耐久上限與目前耐久各 +10%（細劍 1500 → 1650），不加防禦。
	if before.Enhance != 3 || before.Agility != 1 || before.Defense != 0 || before.MaxDurability != 1650 || before.Durability != 1650 {
		t.Fatalf("+3 = %+v", before)
	}
	roller.value = 9999
	sheet, res, err := s.Enhance(ctx, 1, "req-00000009", id, "sharp", 0)
	if err != nil || res.Success {
		t.Fatalf("應失敗: %+v, %v", res, err)
	}
	w := findMainHand(sheet.Character)
	// 還原的是最近一級（堅韌）：耐久回到 1500，銳利與迅捷的加成保留。
	if w.Enhance != 2 || w.MaxDurability != 1500 || w.Durability != 1500 || w.Attack != 10 || w.Agility != 1 ||
		!slices.Equal(w.EnhanceSteps, []string{"sharp", "swift"}) {
		t.Errorf("失敗後 = %+v", w)
	}
}

func TestEnhanceBoostRaisesRate(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name      string
		direction string
		boosters  int
		want      float64
	}{
		{"沒有輔助", "sharp", 0, 0.95},
		{"一個", "sharp", 1, 1},
		{"沉重加輔助", "heavy", 1, 0.9},
		{"四個", "heavy", 4, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, store, _ := newCrafter(t, 1000, map[string]int{"beetle_shell": 4}, 0)
			id := mainHandID(t, store)
			if _, _, err := s.Enhance(ctx, 1, "req-00000001", id, "sharp", 0); err != nil {
				t.Fatal(err)
			}
			sheet, res, err := s.Enhance(ctx, 1, "req-00000002", id, tt.direction, tt.boosters)
			if err != nil || res.Rate < tt.want-1e-9 || res.Rate > tt.want+1e-9 {
				t.Fatalf("成功率 = %+v, %v，want %v", res, err, tt.want)
			}
			if got := sheet.Items["beetle_shell"]; got != 4-tt.boosters {
				t.Errorf("輔助素材剩 %d", got)
			}
		})
	}
}

// 成功率的邊界：抽到剛好等於 成功率 × 10000 就失敗。
func TestEnhanceRollBoundary(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		roll    int
		success bool
	}{{9499, true}, {9500, false}} {
		s, store, roller := newCrafter(t, 1000, nil, 0)
		id := mainHandID(t, store)
		if _, _, err := s.Enhance(ctx, 1, "req-00000001", id, "sharp", 0); err != nil {
			t.Fatal(err)
		}
		roller.value = tt.roll
		_, res, err := s.Enhance(ctx, 1, "req-00000002", id, "sharp", 0)
		if err != nil || res.Success != tt.success {
			t.Errorf("抽到 %d: %+v, %v", tt.roll, res, err)
		}
	}
}

func TestEnhanceRejected(t *testing.T) {
	ctx := context.Background()
	s, store, _ := newCrafter(t, 1000, map[string]int{"beetle_shell": 1}, 0)
	id := mainHandID(t, store)
	var armorID int64
	for _, e := range store[1].Equipment {
		if e.Slot == SlotBody {
			armorID = e.ID
		}
	}
	tests := []struct {
		name, request string
		id            int64
		dir           string
		boosters      int
	}{
		{"請求編號", "x", id, "sharp", 0},
		{"沒有這個方向", "req-00000001", id, "fire", 0},
		{"沒有這件裝備", "req-00000001", 999, "sharp", 0},
		{"不是武器", "req-00000001", armorID, "sharp", 0},
		{"輔助素材不足", "req-00000001", id, "sharp", 2},
		{"輔助素材過多", "req-00000001", id, "sharp", 5},
		{"輔助素材為負", "req-00000001", id, "sharp", -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := s.Enhance(ctx, 1, tt.request, tt.id, tt.dir, tt.boosters)
			var in *InputError
			if !errors.As(err, &in) {
				t.Fatalf("err = %v，want InputError", err)
			}
			if got := store[1]; got.Coins != 1000 || got.Items["beetle_shell"] != 1 || findMainHand(got).Enhance != 0 {
				t.Errorf("被拒絕的請求不應扣款、扣素材或改裝備")
			}
		})
	}
	poor, store2, _ := newCrafter(t, 29, nil, 0)
	if _, _, err := poor.Enhance(ctx, 1, "req-00000001", mainHandID(t, store2), "sharp", 0); err == nil || !strings.Contains(err.Error(), "晶幣不足") {
		t.Errorf("晶幣不足: %v", err)
	}
}

func TestEnhanceMaxLevel(t *testing.T) {
	ctx := context.Background()
	s, store, _ := newCrafter(t, 100000, nil, 0)
	id := mainHandID(t, store)
	for i := range 10 {
		if _, res, err := s.Enhance(ctx, 1, "req-1000000"+strconv.Itoa(i), id, "sharp", 0); err != nil || !res.Success {
			t.Fatalf("第 %d 次: %+v, %v", i+1, res, err)
		}
	}
	if w := findMainHand(store[1]); w.Enhance != 10 || w.Attack != 28 {
		t.Fatalf("+10 = %+v", w)
	}
	if _, _, err := s.Enhance(ctx, 1, "req-20000000", id, "sharp", 0); err == nil || !strings.Contains(err.Error(), "最高") {
		t.Errorf("超過上限: %v", err)
	}
}

func TestEnhanceIdempotent(t *testing.T) {
	ctx := context.Background()
	s, store, roller := newCrafter(t, 1000, nil, 0)
	id := mainHandID(t, store)
	if _, _, err := s.Enhance(ctx, 1, "req-00000001", id, "sharp", 0); err != nil {
		t.Fatal(err)
	}
	asked := len(roller.asked)
	sheet, res, err := s.Enhance(ctx, 1, "req-00000001", id, "sharp", 0)
	if err != nil || res != nil || sheet.Coins != 970 || findMainHand(sheet.Character).Enhance != 1 || len(roller.asked) != asked {
		t.Errorf("重送: 晶幣 %d 結果 %+v err %v，不應再扣款或抽籤", sheet.Coins, res, err)
	}
}

func TestEnhanceHTTP(t *testing.T) {
	s, store, _ := newCharacters(t)
	s.WithRoller((&fixedRoller{}).roll)
	accounts := NewService(newMemStore(), Options{Hash: cheap})
	h := NewHandler(accounts, HandlerOptions{Characters: s})
	ctx := context.Background()
	if _, err := accounts.Register(ctx, "alice", "password-1"); err != nil {
		t.Fatal(err)
	}
	token, a, err := accounts.Login(ctx, "alice", "password-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, a.ID, "小雪", "rapier"); err != nil {
		t.Fatal(err)
	}
	c := store[a.ID]
	c.Coins = 100
	store[a.ID] = c
	id := strconv.FormatInt(findMainHand(c).ID, 10)
	check := func(token, method, path, body string, status int, contains string) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: CookieName, Value: token})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || !strings.Contains(w.Body.String(), contains) {
			t.Fatalf("%s %s %q: %d %s，want %d %s", method, path, body, w.Code, w.Body, status, contains)
		}
	}
	check("", "GET", "/api/enhance", "", 401, "unauthorized")
	check("", "POST", "/api/enhance", `{}`, 401, "unauthorized")
	check(token, "GET", "/api/enhance", "", 200, `"max_level":10`)
	check(token, "GET", "/api/enhance", "", 200, `"id":"heavy","name":"沉重","attack":3,"defense":0,"strength":0,"agility":0,"success_penalty":0.1`)
	body := `{"request_id":"req-00000001","equipment_id":` + id + `,"direction":"sharp"}`
	check(token, "POST", "/api/enhance", body, 200, `"enhance":1,"enhance_steps":["sharp"]`)
	check(token, "POST", "/api/enhance", body, 200, `"enhance":1`)
	check(token, "POST", "/api/enhance", `{"request_id":"req-00000002","equipment_id":`+id+`,"direction":"nope"}`, 400, "invalid_input")
	check(token, "POST", "/api/enhance", `{"request_id":"req-00000003","id":1}`, 400, "invalid_input")
}
