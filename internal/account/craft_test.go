package account

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// fixedRoller 回傳固定的值（超過 n-1 時取 n-1），並記錄被問過的 n。
type fixedRoller struct {
	value int
	asked []int
}

func (f *fixedRoller) roll(n int) int {
	f.asked = append(f.asked, n)
	return min(f.value, n-1)
}

func newCrafter(t *testing.T, coins int, items map[string]int, roll int) (*Characters, memCharacters, *fixedRoller) {
	t.Helper()
	s, store := newShopper(t, coins)
	c := store[1]
	for id, n := range items {
		c.Items[id] = n
	}
	store[1] = c
	r := &fixedRoller{value: roll}
	return s.WithRoller(r.roll).WithForgeSalt(testSalt), store, r
}

func TestCraftEquipmentQuality(t *testing.T) {
	ctx := context.Background()
	// craft_obsidian_armor：晶幣 480、黑曜碎塊 4、燼犬焦皮 5，品質 85～115%，基礎防禦 12。
	tests := []struct {
		name          string
		forging, roll int
		quality       int
		defense       int
		rolled        int // 亂數被問的範圍（上限 − 下限 + 1）
	}{
		{"最低", 0, 0, 85, 10, 31},
		{"中間", 0, 15, 100, 12, 31},
		{"最高", 0, 99, 115, 14, 31},
		{"熟練度提高下限", 40, 0, 95, 11, 21},
		{"下限追上上限", 1000, 0, 115, 14, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, store, roller := newCrafter(t, 500, map[string]int{"obsidian_shard": 4, "ash_pelt": 5}, tt.roll)
			c := store[1]
			c.Forging = tt.forging
			c.Name = "桐生"
			store[1] = c
			sheet, err := craftN(ctx, s, "req-00000001", "craft_obsidian_armor", 1)
			if err != nil {
				t.Fatal(err)
			}
			e := sheet.Equipment[len(sheet.Equipment)-1]
			if e.ItemID != "obsidian_armor" || e.Slot != SlotNone || e.Quality != tt.quality || e.Defense != tt.defense || e.Name != "" {
				t.Errorf("成品 = %+v，want 品質 %d 防禦 %d", e, tt.quality, tt.defense)
			}
			// 只有做出來的這件有署名（CRF-07），原有的裝備沒有。
			if e.Maker != "桐生" || sheet.Equipment[0].Maker != "" {
				t.Errorf("署名 = %q，原有裝備 %q", e.Maker, sheet.Equipment[0].Maker)
			}
			if sheet.Coins != 20 || sheet.Items["obsidian_shard"] != 0 || sheet.Items["ash_pelt"] != 0 || sheet.Forging != tt.forging+1 {
				t.Errorf("扣款與熟練度 = 晶幣 %d 素材 %v 熟練度 %d", sheet.Coins, sheet.Items, sheet.Forging)
			}
			if !slices.Equal(roller.asked, []int{tt.rolled}) {
				t.Errorf("亂數範圍 = %v，want [%d]", roller.asked, tt.rolled)
			}
		})
	}
}

// craftN 製作 quantity 次；武器配方自動帶一個名字。
func craftN(ctx context.Context, s *Characters, requestID, recipeID string, quantity int) (Sheet, error) {
	o := CraftOrder{RequestID: requestID, RecipeID: recipeID, Quantity: quantity}
	if s.content.Recipes[recipeID].Named {
		o.Name = "晨星"
	}
	sheet, _, err := s.Craft(ctx, 1, o)
	return sheet, err
}

// 沒有注入亂數時用真正的亂數：品質一定落在配方範圍內，而且會浮動。
func TestCraftRealRandomStaysInRange(t *testing.T) {
	ctx := context.Background()
	s, _ := newShopper(t, 6000)
	if _, err := s.store.UpdateCharacter(ctx, 1, func(c *Character) error {
		c.Items["wolf_pelt"] = 300
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	seen := map[int]bool{}
	for i := range 90 {
		sheet, err := craftN(ctx, s, fmt.Sprintf("req-%08d", i), "craft_padded_armor", 1)
		if err != nil {
			t.Fatal(err)
		}
		q := sheet.Equipment[len(sheet.Equipment)-1].Quality
		// 熟練度每 4 點讓下限 +1，90 次後下限最高 85 + 22。
		if q < 85 || q > 115 {
			t.Fatalf("品質 %d 超出 85～115", q)
		}
		seen[q] = true
	}
	if len(seen) < 5 {
		t.Errorf("90 次只出現 %d 種品質，應該會浮動", len(seen))
	}
}

func TestCraftBatch(t *testing.T) {
	ctx := context.Background()
	s, _, roller := newCrafter(t, 1000, map[string]int{"wolf_pelt": 30}, 0)
	sheet, err := craftN(ctx, s, "req-00000001", "craft_padded_armor", 3)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Forging != 3 || sheet.Coins != 1000-120 || sheet.Items["wolf_pelt"] != 30-9 {
		t.Errorf("批次 = 熟練度 %d 晶幣 %d 毛皮 %d", sheet.Forging, sheet.Coins, sheet.Items["wolf_pelt"])
	}
	if len(roller.asked) != 3 {
		t.Errorf("每件各抽一次，抽了 %v", roller.asked)
	}
	// 同一批的下限相同（熟練度抽完才累積）。
	for _, e := range sheet.Equipment[len(sheet.Equipment)-3:] {
		if e.Quality != 85 {
			t.Errorf("品質 = %d，want 85", e.Quality)
		}
	}
}

func TestCraftConsumable(t *testing.T) {
	ctx := context.Background()
	s, _, roller := newCrafter(t, 100, map[string]int{"wolf_fang": 2}, 0)
	before, err := s.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := craftN(ctx, s, "req-00000001", "craft_healing_potion", 2)
	if err != nil {
		t.Fatal(err)
	}
	// 一次產出 2 瓶，做 2 次。
	if sheet.Items["healing_potion"] != before.Items["healing_potion"]+4 || sheet.Items["wolf_fang"] != 0 ||
		sheet.Coins != 76 || sheet.Forging != 0 || len(sheet.Equipment) != len(before.Equipment) || len(roller.asked) != 0 {
		t.Errorf("藥水 = %+v 亂數 %v", sheet, roller.asked)
	}
}

func TestCraftIdempotentAndRollback(t *testing.T) {
	ctx := context.Background()
	s, store, _ := newCrafter(t, 100, map[string]int{"wolf_fang": 3, "boar_tusk": 2}, 0)
	if _, err := craftN(ctx, s, "req-00000001", "craft_iron_rapier", 1); err != nil {
		t.Fatal(err)
	}
	n := len(store[1].Equipment)
	// 重送不重複扣款或產出。
	sheet, err := craftN(ctx, s, "req-00000001", "craft_iron_rapier", 1)
	if err != nil || sheet.Coins != 40 || len(sheet.Equipment) != n || sheet.Forging != 1 {
		t.Fatalf("重送 = %+v, %v", sheet, err)
	}
	// 素材用完，新請求被拒絕，狀態不變且不記錄請求編號。
	if _, err := craftN(ctx, s, "req-00000002", "craft_iron_rapier", 1); err == nil {
		t.Fatal("素材不足應拒絕")
	}
	if got := store[1]; got.Coins != 40 || len(got.Equipment) != n || got.Forging != 1 {
		t.Errorf("失敗後 = %+v", got)
	}
	c := store[1]
	c.Coins = 100
	c.Items["wolf_fang"], c.Items["boar_tusk"] = 3, 2
	store[1] = c
	if _, err := craftN(ctx, s, "req-00000002", "craft_iron_rapier", 1); err != nil {
		t.Errorf("補足素材後同編號可重試：%v", err)
	}
}

func TestCraftRejected(t *testing.T) {
	ctx := context.Background()
	rapier := map[string]int{"wolf_fang": 3, "boar_tusk": 2}
	tests := []struct {
		name, request, recipe string
		quantity              int
		coins                 int
		items                 map[string]int
		want                  string
	}{
		{"晶幣不足", "req-00000001", "craft_iron_rapier", 1, 59, rapier, "晶幣不足"},
		{"素材不足", "req-00000001", "craft_iron_rapier", 1, 100, map[string]int{"wolf_fang": 3, "boar_tusk": 1}, "狂鬃獠牙不足"},
		{"批次素材不足", "req-00000001", "craft_padded_armor", 2, 200, map[string]int{"wolf_pelt": 5}, "灰狼毛皮不足"},
		{"批次晶幣不足", "req-00000001", "craft_padded_armor", 2, 79, map[string]int{"wolf_pelt": 6}, "晶幣不足"},
		{"沒有配方", "req-00000001", "craft_nothing", 1, 100, nil, "沒有這個配方"},
		{"請求編號不合法", "x", "craft_iron_rapier", 1, 100, rapier, "請求編號"},
		{"數量 0", "req-00000001", "craft_iron_rapier", 0, 100, rapier, "數量"},
		{"數量過大", "req-00000001", "craft_iron_rapier", 100, 100, rapier, "數量"},
		{"武器不能批次", "req-00000001", "craft_iron_rapier", 2, 200, map[string]int{"wolf_fang": 6, "boar_tusk": 4}, "一次只能鑄一把"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, store, _ := newCrafter(t, tt.coins, tt.items, 0)
			before := store[1]
			_, err := craftN(ctx, s, tt.request, tt.recipe, tt.quantity)
			var in *InputError
			if !errors.As(err, &in) || !strings.Contains(in.Message, tt.want) {
				t.Fatalf("err = %v，want 輸入錯誤含 %q", err, tt.want)
			}
			if got := store[1]; got.Coins != before.Coins || len(got.Equipment) != len(before.Equipment) || got.Forging != 0 {
				t.Errorf("被拒絕的製作不該改變角色：%+v", got)
			}
		})
	}
}

func TestRecipesView(t *testing.T) {
	s, _, _ := newCrafter(t, 70, map[string]int{"wolf_fang": 3, "boar_tusk": 2}, 0)
	sheet, err := s.Get(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	sheet.Forging = 20
	var rapier, armor, axe RecipeView
	var ids []string
	views := s.Recipes(sheet)
	for _, v := range views {
		ids = append(ids, v.Recipe.ID)
		switch v.Recipe.ID {
		case "craft_iron_rapier":
			rapier = v
		case "craft_iron_great_axe":
			axe = v
		case "craft_padded_armor":
			armor = v
		}
		if v.Recipe.Quality == nil && v.Floor != 0 {
			t.Errorf("%s 沒有品質卻有下限 %d", v.Recipe.ID, v.Floor)
		}
	}
	if !slices.IsSorted(ids) || len(ids) < 10 {
		t.Errorf("配方應依 ID 排序：%v", ids)
	}
	if !rapier.CanCraft || !rapier.Recipe.Named || rapier.Floor != 0 || rapier.Owned[0] != 3 || rapier.Owned[1] != 2 {
		t.Errorf("細劍 = %+v", rapier)
	}
	if armor.Floor != 90 || armor.Recipe.Named {
		t.Errorf("護衣 = %+v", armor)
	}
	if axe.CanCraft {
		t.Errorf("雙手斧素材與晶幣不足，應不可製作：%+v", axe)
	}
}

func TestCraftHTTP(t *testing.T) {
	s, store, _ := newCharacters(t)
	s.WithRoller((&fixedRoller{value: 99}).roll).WithForgeSalt(testSalt)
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
	c.Items["wolf_fang"], c.Items["boar_tusk"] = 3, 1
	store[a.ID] = c
	check := func(token, method, path, body string, status int, contains string) string {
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
		return w.Body.String()
	}
	check("", "GET", "/api/recipes", "", 401, "unauthorized")
	check("", "POST", "/api/craft", `{}`, 401, "unauthorized")
	got := check(token, "GET", "/api/recipes", "", 200, `"forging":0`)
	for _, want := range []string{
		`"id":"craft_iron_rapier","item":{"id":"iron_rapier","name":"鐵製細劍"},"kind":"equipment","slot":"main_hand","rarity":"common","quantity":1,"coins":60`,
		`"materials":[{"item":{"id":"wolf_fang","name":"灰狼獠牙"},"quantity":3,"owned":3},{"item":{"id":"boar_tusk","name":"狂鬃獠牙"},"quantity":2,"owned":1}]`,
		`"named":true,"can_craft":false`,
		`"naming":{"max_length":12,"min_percent":60,"max_percent":150}`,
		`"quality":{"min":85,"max":115,"base_min":85},"named":false`,
		`"id":"craft_healing_potion","item":{"id":"healing_potion","name":"回復藥水"},"kind":"consumable","rarity":"common","quantity":2`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("GET /api/recipes 缺少 %s", want)
		}
	}
	check(token, "POST", "/api/craft", `{"request_id":"req-00000001","recipe_id":"craft_iron_rapier","name":"晨星"}`, 400, "不足")
	check(token, "POST", "/api/craft", `{"request_id":"req-00000001","recipe_id":"craft_iron_rapier"}`, 400, "武器名稱")
	check(token, "POST", "/api/craft", `{"request_id":"req-00000002","recipe_id":"craft_healing_potion"}`, 200, `"coins":88`)
	check(token, "POST", "/api/craft", `{"request_id":"req-00000002","recipe_id":"craft_healing_potion"}`, 200, `"coins":88`)
	check(token, "POST", "/api/craft", `{"request_id":"req-00000003","recipe_id":"craft_fang_charm","qty":1}`, 400, "invalid_input")
	c = store[a.ID]
	c.Items["boar_tusk"], c.Items["wolf_pelt"] = 5, 2
	c.Coins = 200
	store[a.ID] = c
	check(token, "POST", "/api/craft", `{"request_id":"req-00000005","recipe_id":"craft_wind_ring"}`, 200, `"quality":120`)
	check(token, "GET", "/api/character", "", 200, `"forging":1`)
	c = store[a.ID]
	c.Items["wolf_fang"], c.Items["boar_tusk"] = 3, 2
	c.Coins = 60
	store[a.ID] = c
	got = check(token, "POST", "/api/craft", `{"request_id":"req-00000006","recipe_id":"craft_iron_rapier","name":" Ｓnow晨星 "}`, 200, `"forged":{"name":"Snow晨星","attack_pct":`)
	if !strings.Contains(got, `"forged_id":`) {
		t.Errorf("鑄造回應缺少 forged_id: %s", got)
	}
}
