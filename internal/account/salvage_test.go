package account

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func TestDismantle(t *testing.T) {
	ctx := context.Background()
	s, store := newShopper(t, 0)
	c := store[1]
	// 細劍配方：狼牙 3、野豬獠牙 2，回收 50% 無條件捨去 → 1、1。
	spare := newEquipment("iron_rapier", *s.content.Items["iron_rapier"].Equipment)
	spare.ID = 900
	c.Equipment = append(c.Equipment, spare)
	store[1] = c
	sheet, err := s.Dismantle(ctx, 1, "req-00000001", 900)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Items["wolf_fang"] != 1 || sheet.Items["boar_tusk"] != 1 || len(sheet.Equipment) != len(c.Equipment)-1 {
		t.Errorf("分解後 素材 %v 裝備 %d 件", sheet.Items, len(sheet.Equipment))
	}
	// 重送不再給素材。
	if sheet, err = s.Dismantle(ctx, 1, "req-00000001", 900); err != nil || sheet.Items["wolf_fang"] != 1 {
		t.Errorf("重送: %v, %v", sheet.Items, err)
	}
}

func TestDismantleRejected(t *testing.T) {
	ctx := context.Background()
	s, store := newShopper(t, 0)
	c := store[1]
	c.Equipment = append(c.Equipment, Equipment{ID: 901, ItemID: "removed_item", Slot: SlotNone})
	store[1] = c
	tests := []struct {
		name string
		id   int64
	}{
		{"穿在身上", c.Equipment[0].ID},
		{"沒有這件裝備", 9999},
		{"沒有配方", 901},
	}
	for i, tt := range tests {
		if _, err := s.Dismantle(ctx, 1, "req-0000000"+strconv.Itoa(i+1), tt.id); !isInput(err) {
			t.Errorf("%s: err = %v，want InputError", tt.name, err)
		}
	}
}

func TestSalvage(t *testing.T) {
	r := content.Recipe{Materials: []content.ItemStack{{ItemID: "a", Quantity: 3}, {ItemID: "b", Quantity: 1}}}
	if got := content.Salvage(r, 0.5); len(got) != 1 || got[0].ItemID != "a" || got[0].Quantity != 1 {
		t.Errorf("Salvage = %+v，捨去為 0 的素材應略過", got)
	}
}

func isInput(err error) bool {
	var in *InputError
	return errors.As(err, &in)
}

func TestDismantleHTTP(t *testing.T) {
	s, store, _ := newCharacters(t)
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
	post := func(token, path, body string) (int, string) {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: CookieName, Value: token})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, _ := post("", "/api/dismantle", `{}`); code != http.StatusUnauthorized {
		t.Errorf("未登入 = %d", code)
	}
	if code, _ := post(token, "/api/repair", `{"request_id":"req-00000001"}`); code != http.StatusNotFound {
		t.Errorf("修理已移除 = %d", code)
	}
	if code, got := post(token, "/api/dismantle", `{"request_id":"req-00000003","equipment_id":`+strconv.FormatInt(c.Equipment[0].ID, 10)+`}`); code != http.StatusBadRequest || !strings.Contains(got, "請先卸下") {
		t.Errorf("分解穿著的裝備 = %d %s", code, got)
	}
}
