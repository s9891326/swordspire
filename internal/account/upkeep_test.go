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

// setEquipment 改寫角色的第 i 件裝備。
func setEquipment(store memCharacters, i int, f func(*Equipment)) {
	c := store[1]
	f(&c.Equipment[i])
	store[1] = c
}

func TestRepair(t *testing.T) {
	ctx := context.Background()
	s, store := newShopper(t, 1000)
	// 主手細劍上限 240，剩 100、+2：缺 140 點，每點 1 晶幣、強化每級 +10% → 140 × 1.2 = 168。
	setEquipment(store, 0, func(e *Equipment) { e.Durability, e.Enhance = 100, 2 })
	sheet, err := s.Repair(ctx, 1, "req-00000001", store[1].Equipment[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if w := findMainHand(sheet.Character); w.Durability != w.MaxDurability || sheet.Coins != 832 {
		t.Errorf("修理後耐久 %d/%d 晶幣 %d，want 全滿、832", w.Durability, w.MaxDurability, sheet.Coins)
	}
	// 重送不再扣款。
	if sheet, err = s.Repair(ctx, 1, "req-00000001", store[1].Equipment[0].ID); err != nil || sheet.Coins != 832 {
		t.Errorf("重送: 晶幣 %d err %v", sheet.Coins, err)
	}
}

func TestRepairAll(t *testing.T) {
	ctx := context.Background()
	s, store := newShopper(t, 1000)
	if len(store[1].Equipment) < 2 {
		t.Fatal("起始裝備不足")
	}
	setEquipment(store, 0, func(e *Equipment) { e.Durability = e.MaxDurability - 10 })
	setEquipment(store, 1, func(e *Equipment) { e.Durability = e.MaxDurability - 5 })
	sheet, err := s.Repair(ctx, 1, "req-00000001", 0)
	if err != nil || sheet.Coins != 985 {
		t.Fatalf("全部修理: 晶幣 %d err %v，want 985", sheet.Coins, err)
	}
	for _, e := range sheet.Equipment {
		if e.Durability != e.MaxDurability {
			t.Errorf("%s 耐久 %d/%d", e.ItemID, e.Durability, e.MaxDurability)
		}
	}
}

func TestRepairRejected(t *testing.T) {
	ctx := context.Background()
	s, store := newShopper(t, 5)
	id := store[1].Equipment[0].ID
	setEquipment(store, 0, func(e *Equipment) { e.Durability = e.MaxDurability - 10 })
	tests := []struct {
		name      string
		requestID string
		id        int64
	}{
		{"晶幣不足", "req-00000001", id},
		{"沒有這件裝備", "req-00000002", 9999},
		{"編號不合法", "bad", id},
	}
	for _, tt := range tests {
		if _, err := s.Repair(ctx, 1, tt.requestID, tt.id); !isInput(err) {
			t.Errorf("%s: err = %v，want InputError", tt.name, err)
		}
	}
	// 失敗不記錄編號：補足晶幣後同一個編號可以再用。
	c := store[1]
	c.Coins = 100
	store[1] = c
	if sheet, err := s.Repair(ctx, 1, "req-00000001", id); err != nil || sheet.Coins != 90 {
		t.Errorf("補足晶幣後: %d, %v", sheet.Coins, err)
	}
	// 沒有損耗時拒絕。
	if _, err := s.Repair(ctx, 1, "req-00000003", 0); !isInput(err) {
		t.Errorf("沒有損耗: err = %v", err)
	}
}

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

func TestSettleWipeLosesDurability(t *testing.T) {
	ctx := context.Background()
	s, store := newShopper(t, 0)
	c := store[1]
	spare := newEquipment("iron_rapier", *s.content.Items["iron_rapier"].Equipment)
	spare.ID = 900
	c.Equipment = append(c.Equipment, spare)
	store[1] = c
	before := store[1].Equipment
	p, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Wear: 3, Wiped: true})
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range store[1].Equipment {
		loss := before[i].Durability - e.Durability
		want := 0
		if e.Slot != SlotNone {
			want = s.content.Character.Upkeep.WipeLoss(e.MaxDurability)
		}
		if e.Slot == SlotMainHand {
			want += 3
		}
		if loss != want {
			t.Errorf("%s（%q）耐久損失 %d，want %d", e.ItemID, e.Slot, loss, want)
		}
	}
	if p.WearTotal != 3+48 {
		t.Errorf("主手總損失 = %d，want 51", p.WearTotal)
	}
	// 沒有全滅時只扣出手的耐久。
	if p, err = s.Settle(ctx, 1, Gain{WeaponID: "rapier", Wear: 2}); err != nil || p.WearTotal != 2 {
		t.Errorf("過關: %d, %v", p.WearTotal, err)
	}
}

func TestUpkeepRules(t *testing.T) {
	u := content.UpkeepRules{RepairCoinsPerPoint: 1.5, RepairEnhanceSurcharge: 0.1, WipeLossRatio: 0.2, SalvageRatio: 0.5}
	if got := u.RepairCost(0, 5); got != 0 {
		t.Errorf("沒有缺少 = %d", got)
	}
	if got := u.RepairCost(3, 0); got != 5 { // 4.5 進位
		t.Errorf("RepairCost(3,0) = %d", got)
	}
	if got := u.RepairCost(10, 10); got != 30 {
		t.Errorf("RepairCost(10,10) = %d", got)
	}
	if got, want := u.WipeLoss(240), 48; got != want {
		t.Errorf("WipeLoss(240) = %d", got)
	}
	if got := u.WipeLoss(1); got != 1 {
		t.Errorf("WipeLoss(1) = %d，至少 1", got)
	}
	if got := (content.UpkeepRules{}).WipeLoss(240); got != 0 {
		t.Errorf("比例 0 = %d", got)
	}
	r := content.Recipe{Materials: []content.ItemStack{{ItemID: "a", Quantity: 3}, {ItemID: "b", Quantity: 1}}}
	if got := u.Salvage(r); len(got) != 1 || got[0].ItemID != "a" || got[0].Quantity != 1 {
		t.Errorf("Salvage = %+v，捨去為 0 的素材應略過", got)
	}
}

func isInput(err error) bool {
	var in *InputError
	return errors.As(err, &in)
}

func TestUpkeepHTTP(t *testing.T) {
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
	c.Coins = 100
	c.Equipment[0].Durability -= 30
	store[a.ID] = c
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
	if code, _ := post("", "/api/repair", `{}`); code != http.StatusUnauthorized {
		t.Errorf("未登入 = %d", code)
	}
	if code, got := post(token, "/api/repair", `{"request_id":"req-00000001"}`); code != http.StatusOK || !strings.Contains(got, `"coins":70`) {
		t.Errorf("全部修理 = %d %s", code, got)
	}
	if code, got := post(token, "/api/repair", `{"request_id":"req-00000002"}`); code != http.StatusBadRequest || !strings.Contains(got, "invalid_input") {
		t.Errorf("沒有損耗 = %d %s", code, got)
	}
	if code, got := post(token, "/api/dismantle", `{"request_id":"req-00000003","equipment_id":`+strconv.FormatInt(c.Equipment[0].ID, 10)+`}`); code != http.StatusBadRequest || !strings.Contains(got, "請先卸下") {
		t.Errorf("分解穿著的裝備 = %d %s", code, got)
	}
}
