package account

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newShopper(t *testing.T, coins int) (*Characters, memCharacters) {
	t.Helper()
	s, store, _ := newCharacters(t)
	if _, err := s.Create(context.Background(), 1, "小雪", "rapier"); err != nil {
		t.Fatal(err)
	}
	c := store[1]
	c.Coins = coins
	store[1] = c
	return s, store
}

func TestShopList(t *testing.T) {
	s, _, _ := newCharacters(t)
	var ids []string
	for _, e := range s.Shop() {
		if e.Price <= 0 {
			t.Errorf("%s 價格 %d", e.Item.ID, e.Price)
		}
		ids = append(ids, e.Item.ID)
	}
	want := "antidote,healing_potion,iron_dagger,iron_great_axe,iron_rapier,iron_spear,iron_sword,leather_armor,loosening_salve,padded_armor,revive_crystal,wooden_shield"
	if got := strings.Join(ids, ","); got != want {
		t.Errorf("商店 = %s", got)
	}
}

func TestBuy(t *testing.T) {
	ctx := context.Background()
	s, _ := newShopper(t, 400)
	sheet, err := s.Buy(ctx, 1, "req-00000001", "healing_potion", 3)
	if err != nil || sheet.Coins != 310 || sheet.Items["healing_potion"] != 6 {
		t.Fatalf("買藥水 = %+v, %v", sheet, err)
	}
	// 重送同一個請求不再扣款。
	sheet, err = s.Buy(ctx, 1, "req-00000001", "healing_potion", 3)
	if err != nil || sheet.Coins != 310 || sheet.Items["healing_potion"] != 6 {
		t.Fatalf("重送 = %+v, %v", sheet, err)
	}
	// 裝備每件是獨立實例，放在背包。
	before := len(sheet.Equipment)
	sheet, err = s.Buy(ctx, 1, "req-00000002", "iron_sword", 2)
	if err != nil || sheet.Coins != 70 || len(sheet.Equipment) != before+2 {
		t.Fatalf("買劍 = %+v, %v", sheet, err)
	}
	last := sheet.Equipment[len(sheet.Equipment)-1]
	if last.Slot != SlotNone || last.Attack != 8 || last.ID == sheet.Equipment[len(sheet.Equipment)-2].ID {
		t.Errorf("新裝備 = %+v", last)
	}
	// 失敗不扣款，也不記錄請求編號。
	if _, err := s.Buy(ctx, 1, "req-00000003", "leather_armor", 1); err == nil {
		t.Fatal("晶幣不足應拒絕")
	}
	if sheet, err = s.Get(ctx, 1); err != nil || sheet.Coins != 70 {
		t.Fatalf("失敗後 = %+v, %v", sheet, err)
	}
}

// 徒手（武器碎裂）時買到可用武器直接裝上主手；有武器時仍放背包。
func TestBuyAutoEquipsWhenUnarmed(t *testing.T) {
	ctx := context.Background()
	s, store := newShopper(t, 1000)
	// 有武器：放背包，主手不變。
	sheet, err := s.Buy(ctx, 1, "req-00000010", "iron_sword", 1)
	if err != nil || sheet.Unarmed || sheet.WeaponID != "rapier" {
		t.Fatalf("有武器時買劍 = %+v, %v", sheet, err)
	}
	if last := sheet.Equipment[len(sheet.Equipment)-1]; last.Slot != SlotNone {
		t.Fatalf("有武器時新劍應在背包: %+v", last)
	}
	// 碎裂後徒手。
	id := mainHandID(t, store)
	if _, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Wear: Wear{EquipmentID: id, Amount: 1, Broken: true}}); err != nil {
		t.Fatal(err)
	}
	if sheet, _ = s.Get(ctx, 1); !sheet.Unarmed {
		t.Fatal("應為徒手")
	}
	// 買非武器不裝備。
	if sheet, err = s.Buy(ctx, 1, "req-00000011", "leather_armor", 1); err != nil || !sheet.Unarmed {
		t.Fatalf("買防具後 = %+v, %v", sheet, err)
	}
	// 買武器：自動裝上，換成該武器，並只裝第一把。
	sheet, err = s.Buy(ctx, 1, "req-00000012", "iron_great_axe", 2)
	if err != nil || sheet.Unarmed || sheet.MainHand == nil || sheet.WeaponID != "great_axe" || len(sheet.SkillIDs) == 0 {
		t.Fatalf("徒手買斧 = %+v, %v", sheet, err)
	}
	worn := 0
	for _, e := range store[1].Equipment {
		if e.Slot == SlotMainHand {
			worn++
		}
	}
	if worn != 1 {
		t.Fatalf("主手應只有 1 把，實際 %d", worn)
	}
	// 重送不重複扣款。
	before := sheet.Coins
	if sheet, err = s.Buy(ctx, 1, "req-00000012", "iron_great_axe", 2); err != nil || sheet.Coins != before {
		t.Fatalf("重送 = %+v, %v", sheet, err)
	}
}

func TestBuyRejected(t *testing.T) {
	tests := []struct {
		name, request, item string
		quantity            int
	}{
		{"晶幣不足", "req-00000001", "revive_crystal", 3},
		{"不販售", "req-00000001", "wolf_fang", 1},
		{"不存在", "req-00000001", "nothing", 1},
		{"數量 0", "req-00000001", "healing_potion", 0},
		{"數量負數", "req-00000001", "healing_potion", -1},
		{"數量過大", "req-00000001", "healing_potion", 100},
		{"請求編號太短", "x", "healing_potion", 1},
		{"請求編號含空白", "req 0000001", "healing_potion", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, store := newShopper(t, 100)
			var input *InputError
			if _, err := s.Buy(context.Background(), 1, tt.request, tt.item, tt.quantity); !errors.As(err, &input) {
				t.Fatalf("err = %v", err)
			}
			if c := store[1]; c.Coins != 100 || c.Items["healing_potion"] != 3 {
				t.Errorf("被拒絕後 = %+v", c)
			}
		})
	}
}

func TestSell(t *testing.T) {
	ctx := context.Background()
	s, store := newShopper(t, 0)
	c := store[1]
	c.Items["wolf_pelt"] = 4
	store[1] = c

	sheet, err := s.SellItem(ctx, 1, "req-00000001", "wolf_pelt", 3)
	if err != nil || sheet.Coins != 30 || sheet.Items["wolf_pelt"] != 1 {
		t.Fatalf("賣素材 = %+v, %v", sheet, err)
	}
	if sheet, err = s.SellItem(ctx, 1, "req-00000001", "wolf_pelt", 3); err != nil || sheet.Coins != 30 {
		t.Fatalf("重送 = %+v, %v", sheet, err)
	}
	if sheet, err = s.SellItem(ctx, 1, "req-00000002", "wolf_pelt", 1); err != nil || sheet.Coins != 40 {
		t.Fatalf("賣光 = %+v, %v", sheet, err)
	}
	if _, kept := sheet.Items["wolf_pelt"]; kept {
		t.Error("數量歸零的道具應移除")
	}

	for _, tt := range []struct {
		name, item string
		quantity   int
	}{{"持有不足", "healing_potion", 4}, {"沒有持有", "wolf_fang", 1}, {"裝備要用裝備編號", "iron_sword", 1}, {"未知", "nothing", 1}} {
		var input *InputError
		if _, err := s.SellItem(ctx, 1, "req-00000009", tt.item, tt.quantity); !errors.As(err, &input) {
			t.Errorf("%s：err = %v", tt.name, err)
		}
	}
}

func TestSellEquipment(t *testing.T) {
	ctx := context.Background()
	s, _ := newShopper(t, 0)
	if _, err := s.Buy(ctx, 1, "req-00000001", "iron_sword", 1); err == nil {
		t.Fatal("沒有晶幣應買不起")
	}
	if _, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Coins: 200, Items: map[string]int{"fang_charm": 1}}); err != nil {
		t.Fatal(err)
	}
	sheet, err := s.Buy(ctx, 1, "req-00000002", "iron_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	var sword, charm, worn int64
	for _, e := range sheet.Equipment {
		switch {
		case e.Slot == SlotMainHand:
			worn = e.ID
		case e.ItemID == "iron_sword":
			sword = e.ID
		case e.ItemID == "fang_charm":
			charm = e.ID
		}
	}
	coins := sheet.Coins

	var input *InputError
	if _, err := s.SellEquipment(ctx, 1, "req-00000003", worn); !errors.As(err, &input) {
		t.Errorf("賣穿著的裝備 err = %v", err)
	}
	if _, err := s.SellEquipment(ctx, 1, "req-00000003", 999); !errors.As(err, &input) {
		t.Errorf("賣不存在的裝備 err = %v", err)
	}
	sheet, err = s.SellEquipment(ctx, 1, "req-00000004", sword)
	if err != nil || sheet.Coins != coins+40 {
		t.Fatalf("賣劍 = %+v, %v", sheet, err)
	}
	// 重送不會再加錢。
	if sheet, err = s.SellEquipment(ctx, 1, "req-00000004", sword); err != nil || sheet.Coins != coins+40 {
		t.Fatalf("重送 = %+v, %v", sheet, err)
	}
	for _, e := range sheet.Equipment {
		if e.ID == sword {
			t.Fatal("賣出的裝備仍在背包")
		}
	}
	if sheet, err = s.SellEquipment(ctx, 1, "req-00000005", charm); err != nil || sheet.Coins != coins+100 {
		t.Fatalf("賣護符 = %+v, %v", sheet, err)
	}
}

func TestShopHandler(t *testing.T) {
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
	check("", "GET", "/api/shop", "", 401, "unauthorized")
	check("", "POST", "/api/shop/buy", `{}`, 401, "unauthorized")
	check(token, "GET", "/api/character", "", 200, `"description":"`+s.content.Items["healing_potion"].Description+`"`)
	check(token, "GET", "/api/shop", "", 200, `{"id":"healing_potion","name":"回復藥水","kind":"consumable","price":30,"stats":["回復 HP 40%","解除出血"]}`)
	check(token, "GET", "/api/shop", "", 200, `"kind":"equipment","slot":"main_hand","price":120`)
	check(token, "POST", "/api/shop/buy", `{"request_id":"req-00000001","item_id":"healing_potion","quantity":1}`, 400, "晶幣不足")
	c := store[a.ID]
	c.Coins = 100
	store[a.ID] = c
	check(token, "POST", "/api/shop/buy", `{"request_id":"req-00000001","item_id":"healing_potion","quantity":2}`, 200, `"coins":40`)
	check(token, "POST", "/api/shop/buy", `{"request_id":"req-00000001","item_id":"healing_potion","quantity":2}`, 200, `"coins":40`)
	check(token, "POST", "/api/shop/buy", `{"request_id":"req-00000002","item_id":"healing_potion","quantity":1,"equipment_id":2}`, 400, "equipment_id")
	check(token, "POST", "/api/shop/buy", `{"request_id":"req-00000002","item_id":"healing_potion","qty":1}`, 400, "invalid_input")
	check(token, "POST", "/api/shop/sell", `{"request_id":"req-00000003","item_id":"healing_potion","quantity":2}`, 200, `"coins":60`)
	check(token, "POST", "/api/shop/sell", `{"request_id":"req-00000004","quantity":1}`, 400, "其中之一")
	check(token, "POST", "/api/shop/sell", `{"request_id":"req-00000004","item_id":"wolf_fang","equipment_id":2}`, 400, "其中之一")
	check(token, "POST", "/api/shop/sell", `{"request_id":"req-00000004","equipment_id":1}`, 400, "穿在身上")
	check(token, "POST", "/api/shop/sell", `{"request_id":"req-00000005","equipment_id":2,"quantity":2}`, 400, "一次只能賣一件")
}

// 爬塔期間不能分配屬性、換裝、買賣與製作，其他操作不受影響。
func TestRunBlocksCharacterChanges(t *testing.T) {
	s, store, _ := newCharacters(t)
	accounts := NewService(newMemStore(), Options{Hash: cheap})
	running := false
	h := NewHandler(accounts, HandlerOptions{Characters: s, Busy: func(int64) bool { return running }})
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
	post := func(path, body string) (int, string) {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: CookieName, Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	buy := `{"request_id":"req-00000001","item_id":"healing_potion","quantity":1}`
	running = true
	for path, body := range map[string]string{
		"/api/shop/buy": buy, "/api/shop/sell": buy, "/api/character/attributes": `{"strength":1}`,
		"/api/character/equipment": `{"equipment_id":1,"slot":"main_hand"}`,
		"/api/craft":               `{"request_id":"req-00000009","recipe_id":"craft_healing_potion"}`,
		"/api/dismantle":           `{"request_id":"req-00000011","equipment_id":1}`,
	} {
		if code, got := post(path, body); code != http.StatusConflict || !strings.Contains(got, "in_run") {
			t.Errorf("%s 爬塔中 = %d %s，want 409 in_run", path, code, got)
		}
	}
	if store[a.ID].Coins != 100 {
		t.Errorf("被拒絕的買賣不該扣款：%d", store[a.ID].Coins)
	}
	running = false
	if code, got := post("/api/shop/buy", buy); code != http.StatusOK {
		t.Errorf("回城後買賣 = %d %s", code, got)
	}
	// 未登入仍是 401，不洩漏爬塔狀態。
	running = true
	r := httptest.NewRequest("POST", "/api/shop/buy", strings.NewReader(buy))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("未登入 = %d", w.Code)
	}
}
