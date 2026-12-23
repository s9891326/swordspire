package account

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// memCharacters 是記憶體中的 CharacterStore。
type memCharacters map[int64]Character

func (m memCharacters) CreateCharacter(_ context.Context, id int64, c Character) error {
	if _, ok := m[id]; ok {
		return ErrCharacterExists
	}
	for _, other := range m {
		if strings.EqualFold(other.Name, c.Name) {
			return ErrNameTaken
		}
	}
	m[id] = saved(c)
	return nil
}

// saved 模擬資料庫保存：給新裝備編號、移除歸零的道具。
func saved(c Character) Character {
	c.Equipment = slices.Clone(c.Equipment)
	for i := range c.Equipment {
		if c.Equipment[i].ID == 0 {
			c.Equipment[i].ID = int64(i + 1)
		}
	}
	c.Loadouts = maps.Clone(c.Loadouts)
	c.Counters, c.Quests = maps.Clone(c.Counters), maps.Clone(c.Quests)
	c.LockedItems = slices.Clone(c.LockedItems)
	maps.DeleteFunc(c.Items, func(_ string, n int) bool { return n == 0 })
	return c
}

func (m memCharacters) Character(_ context.Context, id int64) (Character, error) {
	c, ok := m[id]
	if !ok {
		return Character{}, ErrNoCharacter
	}
	c.Proficiency, c.Items = maps.Clone(c.Proficiency), maps.Clone(c.Items)
	c.Equipment = slices.Clone(c.Equipment)
	c.Loadouts = maps.Clone(c.Loadouts)
	c.Counters, c.Quests = maps.Clone(c.Counters), maps.Clone(c.Quests)
	c.LockedItems = slices.Clone(c.LockedItems)
	return c, nil
}

func (m memCharacters) UpdateCharacter(ctx context.Context, id int64, change func(*Character) error) (Character, error) {
	c, err := m.Character(ctx, id)
	if err != nil {
		return Character{}, err
	}
	if err := change(&c); err != nil {
		return Character{}, err
	}
	m[id] = saved(c)
	return m[id], nil
}

func newCharacters(t *testing.T) (*Characters, memCharacters, *content.Content) {
	t.Helper()
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	store := memCharacters{}
	// 收據以 store 的位址為鍵；舊 store 被回收後位址可能重用，所以每個新 store 都清掉舊收據。
	clear(receipts)
	return NewCharacters(store, c), store, c
}

func TestCreateCharacterValidation(t *testing.T) {
	tests := []struct {
		name, weapon string
		ok           bool
	}{
		{"小雪", "rapier", true},
		{"Ab", "rapier", true},
		{"一二三四五六七八九十甲乙", "rapier", true}, // 12 字
		{"㐀䶿一鿿09azAZ", "rapier", true},
		{"雪", "rapier", false},
		{"一二三四五六七八九十甲乙丙", "rapier", false}, // 13 字
		{"", "rapier", false},
		{"小 雪", "rapier", false},
		{" 小雪", "rapier", false},
		{"小雪\n", "rapier", false},
		{"小_雪", "rapier", false},
		{"<b>", "rapier", false},
		{"ａｂ", "rapier", false},                           // 全形英文
		{"аb", "rapier", false},                           // 西里爾字母
		{"小雪" + string(rune(0x200B)), "rapier", false},    // 零寬空格
		{string([]rune{0xF900, 0xF901}), "rapier", false}, // 相容漢字
		{"小雪", "spoon", false},
	}
	for _, tt := range tests {
		s, store, _ := newCharacters(t)
		_, err := s.Create(context.Background(), 1, tt.name, tt.weapon)
		var input *InputError
		switch {
		case tt.ok && err != nil:
			t.Errorf("%q %s: %v", tt.name, tt.weapon, err)
		case !tt.ok && (!errors.As(err, &input) || input.Message == "" || len(store) != 0):
			t.Errorf("%q %s: err = %v，應拒絕並說明原因", tt.name, tt.weapon, err)
		}
	}
}

func TestNewCharacterSheet(t *testing.T) {
	ctx := context.Background()
	s, _, c := newCharacters(t)
	if _, err := s.Get(ctx, 1); !errors.Is(err, ErrNoCharacter) {
		t.Fatalf("Get = %v", err)
	}
	sheet, err := s.Create(ctx, 1, "小雪", "rapier")
	if err != nil {
		t.Fatal(err)
	}
	want := Stats{HP: 200, SP: 100, Attack: 8, Defense: 4, Strength: 4, Agility: 10}
	if sheet.Stats != want || sheet.Level != 1 || sheet.ExpNext != 60 || sheet.UnspentPoints != 0 ||
		!slices.Equal(sheet.SkillIDs, c.Weapons["rapier"].SkillIDs[:1]) {
		t.Errorf("sheet = %+v", sheet)
	}
	if _, err := s.Create(ctx, 1, "阿凱", "rapier"); !errors.Is(err, ErrCharacterExists) {
		t.Errorf("同帳號第二名角色 = %v", err)
	}
	if _, err := s.Create(ctx, 2, "小雪", "rapier"); !errors.Is(err, ErrNameTaken) {
		t.Errorf("重名 = %v", err)
	}
}

func TestSettle(t *testing.T) {
	// 升到 2、3 級各需 60、100 經驗。
	tests := []struct {
		name               string
		exp                int
		level, rest, gains int
	}{
		{"差一點升級", 59, 1, 59, 0},
		{"剛好升級", 60, 2, 0, 1},
		{"連升兩級有剩", 165, 3, 5, 2},
		{"滿級後不累積", 1_000_000, 50, 0, 49},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			s, _, _ := newCharacters(t)
			if _, err := s.Create(ctx, 1, "小雪", "rapier"); err != nil {
				t.Fatal(err)
			}
			p, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Exp: tt.exp})
			if err != nil {
				t.Fatal(err)
			}
			sheet, err := s.Get(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			if p.Level != tt.level || p.LevelsGained != tt.gains || p.PointsGained != 3*tt.gains ||
				sheet.Exp != tt.rest || sheet.UnspentPoints != 3*tt.gains ||
				sheet.Stats.HP != 200+12*(tt.level-1) || sheet.Stats.SP != 100+2*(tt.level-1) {
				t.Errorf("progress = %+v，sheet = %+v", p, sheet)
			}
		})
	}
}

func TestSettleAccumulates(t *testing.T) {
	ctx := context.Background()
	s, _, c := newCharacters(t)
	if _, err := s.Create(ctx, 1, "小雪", "rapier"); err != nil {
		t.Fatal(err)
	}
	skills := c.Weapons["rapier"].SkillIDs
	steps := []struct {
		hits     int
		unlocked []string
		known    int
	}{
		{19, nil, 1},
		{1, skills[1:2], 2},   // 20
		{120, skills[2:4], 4}, // 140，一次解鎖兩招
		{5, nil, 4},           // 不重複回報
	}
	for _, step := range steps {
		p, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Proficiency: step.hits, Coins: 12, Items: map[string]int{"wolf_pelt": 1}})
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := s.Get(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(p.Unlocked, step.unlocked) || !slices.Equal(sheet.SkillIDs, skills[:step.known]) ||
			p.Proficiency != sheet.Proficiency["rapier"] {
			t.Errorf("命中 %d：progress = %+v，劍技 = %v", step.hits, p, sheet.SkillIDs)
		}
	}
	sheet, err := s.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Coins != 48 || !reflect.DeepEqual(sheet.Items, map[string]int{"healing_potion": 3, "revive_crystal": 1, "wolf_pelt": 4}) || sheet.Proficiency["rapier"] != 145 {
		t.Errorf("sheet = %+v", sheet)
	}
}

func TestAllocate(t *testing.T) {
	const huge = int(^uint(0) >> 1)
	tests := []struct {
		name   string
		points Points
		ok     bool
	}{
		{"全部力量", Points{Strength: 3}, true},
		{"分開分配", Points{Strength: 1, Agility: 2}, true},
		{"追加能力", Points{Vitality: 1, Spirit: 1, Luck: 1}, true},
		{"超過一點", Points{Strength: 2, Luck: 2}, false},
		{"零點", Points{}, false},
		{"負值", Points{Vitality: -1, Agility: 2}, false},
		{"相加溢位", Points{Strength: huge, Luck: huge}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			s, store, _ := newCharacters(t)
			store[1] = Character{Name: "小雪", WeaponID: "rapier", Level: 2, UnspentPoints: 3}
			sheet, err := s.Allocate(ctx, 1, tt.points)
			var input *InputError
			if !tt.ok {
				if !errors.As(err, &input) || store[1].UnspentPoints != 3 || store[1].StrengthPoints != 0 {
					t.Errorf("err = %v，角色 = %+v", err, store[1])
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			w := tt.points
			if sheet.UnspentPoints != 3-w.Strength-w.Agility-w.Vitality-w.Spirit-w.Luck ||
				sheet.Stats.Strength != 4+w.Strength || sheet.Stats.Agility != 10+w.Agility ||
				sheet.Stats.Vitality != w.Vitality || sheet.Stats.Spirit != w.Spirit || sheet.Stats.Luck != w.Luck {
				t.Errorf("sheet = %+v", sheet)
			}
		})
	}
}

// 體力提高最大 HP 並每滿 4 點防禦 +1，精神提高最大 SP（CHR-07）。
func TestExtraAttributeStats(t *testing.T) {
	s, store, _ := newCharacters(t)
	for _, tt := range []struct{ vitality, spirit, hp, sp, defense int }{
		{0, 0, 200, 100, 0},
		{3, 1, 230, 104, 0},
		{4, 2, 240, 108, 1},
		{11, 10, 310, 140, 2},
	} {
		store[1] = Character{Name: "小雪", WeaponID: "rapier", Level: 1, VitalityPoints: tt.vitality, SpiritPoints: tt.spirit}
		sheet, err := s.Get(context.Background(), 1)
		if err != nil {
			t.Fatal(err)
		}
		if sheet.Stats.HP != tt.hp || sheet.Stats.SP != tt.sp || sheet.Stats.Defense != tt.defense {
			t.Errorf("體力 %d 精神 %d：%+v", tt.vitality, tt.spirit, sheet.Stats)
		}
	}
}

func TestCharacterHandler(t *testing.T) {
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
	// check 以指定的 token 送出請求並確認狀態碼與內文。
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
	const create = `{"name":"小雪","weapon":"rapier"}`
	check("", "GET", "/api/character", "", 401, "unauthorized")
	check("", "POST", "/api/character", create, 401, "unauthorized")
	check("", "POST", "/api/character/attributes", `{"strength":1}`, 401, "unauthorized")
	check(token, "GET", "/api/character", "", 404, "no_character")
	check(token, "POST", "/api/character", `{"name":"小雪","weapon":"rapier","level":50}`, 400, "invalid_input")
	check(token, "POST", "/api/character", `{"name":"雪","weapon":"rapier"}`, 400, "角色名稱需為")
	store[99] = Character{Name: "阿凱", WeaponID: "rapier", Level: 1}
	check(token, "POST", "/api/character", `{"name":"阿凱","weapon":"rapier"}`, 409, "name_taken")
	check(token, "POST", "/api/character", create, 201, `"name":"小雪"`)
	check(token, "POST", "/api/character", create, 409, "character_exists")
	check(token, "GET", "/api/character", "", 200,
		`"skills":[{"id":"meteor_thrust","name":"流星刺","unlock_at":0,"unlocked":true,"equipped":true,"info":{"id":"meteor_thrust"`)
	check("", "GET", "/api/moves", "", 401, "unauthorized")
	check(token, "GET", "/api/moves", "", 200, `"id":"basic:rapier"`)
	check(token, "POST", "/api/character/attributes", `{"strength":1}`, 400, "屬性點不足")
	check(token, "POST", "/api/character/attributes", `{"strength":1.5}`, 400, "invalid_input")
	c := store[a.ID]
	c.UnspentPoints, c.Items = 3, map[string]int{"wolf_fang": 2}
	store[a.ID] = c
	check(token, "POST", "/api/character/attributes", `{"agility":2}`, 200, `"unspent_points":1`)
	check("", "POST", "/api/character/equipment", `{"equipment_id":1,"slot":""}`, 401, "unauthorized")
	check(token, "POST", "/api/character/equipment", `{"equipment_id":1,"slot":""}`, 400, "主手不能空著")
	check(token, "POST", "/api/character/equipment", `{"equipment_id":"1"}`, 400, "invalid_input")
	check(token, "POST", "/api/character/equipment", `{"equipment_id":2,"slot":""}`, 200, `"slot":""`)
	check(token, "GET", "/api/character", "", 200, `"quantity":2`)
	check(token, "GET", "/api/character", "", 200, `"attribute_help":{"strength":"攻擊力 +2`)
}

// UpdateCharacterOnce 以請求編號記錄已執行的更新；change 失敗時不記錄。
func (m memCharacters) UpdateCharacterOnce(ctx context.Context, id int64, requestID string, change func(*Character) error) (Character, error) {
	key := fmt.Sprintf("%d/%d/%s", reflect.ValueOf(m).Pointer(), id, requestID) // 每個記憶體 store 各自記錄
	if receipts[key] {
		return m.Character(ctx, id)
	}
	c, err := m.UpdateCharacter(ctx, id, change)
	if err == nil {
		receipts[key] = true
	}
	return c, err
}

var receipts = map[string]bool{}

// 擊敗樓層 BOSS 解鎖的起始關按層記錄，只會往上調整。
func TestSettleUnlocks(t *testing.T) {
	ctx := context.Background()
	s, store, _ := newCharacters(t)
	if _, err := s.Create(ctx, 1, "小雪", "rapier"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ unlock, want []int }{
		{nil, nil},
		{[]int{11}, []int{11}},
		{[]int{51, 101}, []int{51, 1}},
		{[]int{11}, []int{51, 1}},
		{[]int{111}, []int{51, 11}},
	} {
		if _, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Coins: 1, Unlocks: step.unlock}); err != nil {
			t.Fatal(err)
		}
		got, err := store.Character(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.UnlockedStages, step.want) {
			t.Errorf("解鎖 %v 後 = %v，want %v", step.unlock, got.UnlockedStages, step.want)
		}
	}
}

func TestSettleOnce(t *testing.T) {
	s, _, c := newCharacters(t)
	ctx := t.Context()
	if _, err := s.Create(ctx, 1, "測試者", "rapier"); err != nil {
		t.Fatal(err)
	}
	before, err := s.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	tower := c.Rules.Tower
	for name, tt := range map[string]struct {
		id string
		g  Gain
	}{
		"沒有編號":   {"", Gain{Coins: 5}},
		"負數":     {"a", Gain{Coins: -5}},
		"未知的武器":  {"a", Gain{WeaponID: "nope"}},
		"未知的道具":  {"a", Gain{Items: map[string]int{"nope": 1}}},
		"道具過多":   {"a", Gain{Items: map[string]int{"healing_potion": maxGainItems + 1}}},
		"負的擊倒數":  {"a", Gain{Kills: map[string]int{"x": -1}}},
		"起始關超出塔": {"a", Gain{Unlocks: []int{len(tower.Layers)*tower.StagesPerLayer + 1}}},
	} {
		if err := s.SettleOnce(ctx, 1, tt.id, tt.g); err == nil {
			t.Errorf("%s：應該被拒絕", name)
		}
	}
	if after, _ := s.Get(ctx, 1); after.Coins != before.Coins {
		t.Errorf("被拒絕的結算改變了晶幣：%d → %d", before.Coins, after.Coins)
	}
	if err := s.SettleOnce(ctx, 1, "a", Gain{Coins: 5}); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.Get(ctx, 1); after.Coins != before.Coins+5 {
		t.Errorf("晶幣 = %d，want %d", after.Coins, before.Coins+5)
	}
}
