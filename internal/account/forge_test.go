package account

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/content"
)

var testSalt = []byte("test-salt")

func TestNormalizeName(t *testing.T) {
	tests := []struct {
		raw, name, key string
		ok             bool
	}{
		{"晨星", "晨星", "晨星", true},
		{"  晨星　", "晨星", "晨星", true},
		{"ＡＢｃ１２", "ABc12", "abc12", true},
		{"一二三四五六七八九十甲乙", "一二三四五六七八九十甲乙", "一二三四五六七八九十甲乙", true},
		{"一二三四五六七八九十甲乙丙", "", "", false},
		{"", "", "", false},
		{"   ", "", "", false},
		{"晨 星", "", "", false},
		{"晨星!", "", "", false},
		{"a_b", "", "", false},
		{"ひかり", "", "", false},
		{"é", "", "", false},
		{"\xff", "", "", false},
	}
	for _, tt := range tests {
		name, key, err := normalizeName(tt.raw, 12)
		if (err == nil) != tt.ok || name != tt.name || key != tt.key {
			t.Errorf("normalizeName(%q) = %q, %q, %v", tt.raw, name, key, err)
		}
	}
}

func TestForgePercentsRange(t *testing.T) {
	q := content.QualityRange{Min: 60, Max: 150}
	seen := map[int]bool{}
	same := 0
	for i := range 3000 {
		a, s, g := forgePercents(testSalt, "2026-01-01", "iron_sword", string(rune(0x4e00+i)), q)
		for _, v := range []int{a, s, g} {
			if v < q.Min || v > q.Max {
				t.Fatalf("百分比 %d 超出範圍", v)
			}
			seen[v] = true
		}
		if a == s && s == g {
			same++
		}
	}
	if len(seen) != 91 || same > 10 {
		t.Errorf("出現 %d 種數值、三項相同 %d 次，應各自均勻分布", len(seen), same)
	}
}

// forgeOnce 讓角色在時間 at 以名字 name 鑄一把 recipe 的武器。
func forgeOnce(t *testing.T, salt []byte, at, recipe, name string) Equipment {
	t.Helper()
	s, _, _ := newCrafter(t, 1000, map[string]int{"wolf_fang": 4, "wolf_pelt": 4, "beetle_shell": 4, "boar_tusk": 4}, 0)
	now, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	s.WithForgeSalt(salt).WithClock(func() time.Time { return now })
	sheet, id, err := s.Craft(context.Background(), 1, CraftOrder{RequestID: "req-00000001", RecipeID: recipe, Quantity: 1, Name: name})
	if err != nil {
		t.Fatal(err)
	}
	e := sheet.Equipment[len(sheet.Equipment)-1]
	if id == 0 && e.ID != 0 {
		t.Fatalf("forged = %d，成品 %+v", id, e)
	}
	return e
}

// 隨機部分固定時，同一天同名的名字部分仍然固定；隨機部分見 TestForgeRandomness。
func TestForgeDeterministic(t *testing.T) {
	type rolls struct{ a, s, g int }
	of := func(e Equipment) rolls { return rolls{e.AttackPct, e.StrengthPct, e.AgilityPct} }
	// 台灣時間 2026-03-02 00:00 起到 23:59 是同一天。
	base := forgeOnce(t, testSalt, "2026-03-01T16:00:00Z", "craft_iron_sword", "Dawn")
	for _, same := range []Equipment{
		forgeOnce(t, testSalt, "2026-03-02T15:59:59Z", "craft_iron_sword", " ｄａｗｎ "),
		forgeOnce(t, testSalt, "2026-03-02T08:00:00+08:00", "craft_iron_sword", "DAWN"),
	} {
		if of(same) != of(base) || same.Attack != base.Attack {
			t.Errorf("同一天同名 = %+v，want %+v", same, base)
		}
	}
	for name, other := range map[string]Equipment{
		"換日":  forgeOnce(t, testSalt, "2026-03-02T16:00:00Z", "craft_iron_sword", "Dawn"),
		"換名":  forgeOnce(t, testSalt, "2026-03-01T16:00:00Z", "craft_iron_sword", "Dusk"),
		"換武器": forgeOnce(t, testSalt, "2026-03-01T16:00:00Z", "craft_iron_rapier", "Dawn"),
		"換鹽值": forgeOnce(t, []byte("other"), "2026-03-01T16:00:00Z", "craft_iron_sword", "Dawn"),
	} {
		if of(other) == of(base) {
			t.Errorf("%s 後數值仍是 %+v", name, base)
		}
	}
	// 鐵劍基礎只有攻擊 8，力量與敏捷維持 0。
	if base.Name != "Dawn" || base.Attack != content.ScaleStat(8, base.AttackPct) || base.Strength != 0 || base.Agility != 0 || base.Quality != 100 {
		t.Errorf("成品 = %+v", base)
	}
}

func TestForgeResendAcrossDays(t *testing.T) {
	ctx := context.Background()
	s, store, roller := newCrafter(t, 1000, map[string]int{"wolf_fang": 6, "beetle_shell": 4}, 0)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	s.WithClock(func() time.Time { return now })
	hero := store[1]
	hero.Name = "桐生"
	store[1] = hero
	order := CraftOrder{RequestID: "req-00000001", RecipeID: "craft_iron_sword", Quantity: 1, Name: "晨星"}
	first, id, err := s.Craft(ctx, 1, order)
	if err != nil {
		t.Fatal(err)
	}
	// 假的儲存層保存時給編號；以保存後的狀態為準。
	n := len(store[1].Equipment)
	if first.Forging != 1 || !slices.Equal(roller.asked, []int{91, 91, 91}) {
		t.Errorf("鑄造 = 熟練度 %d 亂數 %v", first.Forging, roller.asked)
	}
	now = now.AddDate(0, 0, 1)
	again, againID, err := s.Craft(ctx, 1, order)
	if err != nil {
		t.Fatal(err)
	}
	a, b := first.Equipment[n-1], again.Equipment[n-1]
	if a.Maker != "桐生" || b.Maker != "桐生" {
		t.Errorf("署名 = %q，重送後 %q", a.Maker, b.Maker)
	}
	if againID != id || again.Coins != first.Coins || len(again.Equipment) != n || a.Attack != b.Attack || a.AttackPct != b.AttackPct {
		t.Errorf("重送 = %+v（%d），want %+v（%d）", b, againID, a, id)
	}
}

func TestForgeRejected(t *testing.T) {
	ctx := context.Background()
	s, store, _ := newCrafter(t, 1000, map[string]int{"wolf_fang": 6, "beetle_shell": 4, "wolf_pelt": 4}, 0)
	before := store[1]
	for name, o := range map[string]CraftOrder{
		"沒有名字":  {RequestID: "req-00000001", RecipeID: "craft_iron_sword", Quantity: 1},
		"名字不合法": {RequestID: "req-00000001", RecipeID: "craft_iron_sword", Quantity: 1, Name: "晨星!"},
		"防具取名":  {RequestID: "req-00000001", RecipeID: "craft_padded_armor", Quantity: 1, Name: "晨星"},
	} {
		_, _, err := s.Craft(ctx, 1, o)
		var in *InputError
		if !errors.As(err, &in) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if got := store[1]; got.Coins != before.Coins || len(got.Equipment) != len(before.Equipment) {
		t.Errorf("被拒絕後 = %+v", got)
	}
	s.WithForgeSalt(nil)
	if _, _, err := s.Craft(ctx, 1, CraftOrder{RequestID: "req-00000002", RecipeID: "craft_iron_sword", Quantity: 1, Name: "晨星"}); err == nil || !strings.Contains(err.Error(), "鹽值") {
		t.Errorf("沒有鹽值: err = %v", err)
	}
}

type memSecrets map[string][]byte

func (m memSecrets) Secret(_ context.Context, name string, candidate []byte) ([]byte, error) {
	if _, ok := m[name]; !ok {
		m[name] = candidate
	}
	return m[name], nil
}

func TestLoadForgeSalt(t *testing.T) {
	store := memSecrets{}
	first, err := LoadForgeSalt(context.Background(), store)
	if err != nil || len(first) != 32 {
		t.Fatalf("salt = %x, %v", first, err)
	}
	if again, err := LoadForgeSalt(context.Background(), store); err != nil || !bytes.Equal(first, again) {
		t.Errorf("重啟後 = %x, %v", again, err)
	}
}

func TestBlendForge(t *testing.T) {
	q := content.QualityRange{Min: 60, Max: 150}
	tests := []struct {
		name                  string
		named, random, weight int
		want                  int
	}{
		{"全由名字決定", 150, 60, 100, 150},
		{"全由隨機決定", 150, 60, 0, 60},
		{"各半取平均", 150, 60, 50, 105},
		{"各半四捨五入", 61, 60, 50, 61},
		{"名字最差加隨機最好", 60, 150, 50, 105},
		{"上下限", 150, 150, 50, 150},
		{"下限", 60, 60, 50, 60},
	}
	for _, tt := range tests {
		if got := blendForge(tt.named, tt.random, tt.weight, q); got != tt.want {
			t.Errorf("%s: blendForge(%d, %d, %d) = %d, want %d", tt.name, tt.named, tt.random, tt.weight, got, tt.want)
		}
	}
	for named := q.Min; named <= q.Max; named++ {
		for random := q.Min; random <= q.Max; random += 7 {
			for _, w := range []int{0, 25, 50, 100} {
				if got := blendForge(named, random, w, q); got < q.Min || got > q.Max {
					t.Fatalf("blendForge(%d, %d, %d) = %d 超出範圍", named, random, w, got)
				}
			}
		}
	}
}

// 同一天、同一名字，隨機結果不同就會鑄出不同數值：好名字不保證每次都是好武器。
func TestForgeRandomness(t *testing.T) {
	forgeWith := func(roll int) Equipment {
		s, _, _ := newCrafter(t, 1000, map[string]int{"wolf_fang": 4, "wolf_pelt": 4, "beetle_shell": 4, "boar_tusk": 4}, roll)
		now := time.Date(2026, 3, 2, 4, 0, 0, 0, time.UTC)
		s.WithForgeSalt(testSalt).WithClock(func() time.Time { return now })
		sheet, _, err := s.Craft(context.Background(), 1, CraftOrder{RequestID: "req-00000001", RecipeID: "craft_iron_sword", Quantity: 1, Name: "Dawn"})
		if err != nil {
			t.Fatal(err)
		}
		return sheet.Equipment[len(sheet.Equipment)-1]
	}
	low, high := forgeWith(0), forgeWith(90)
	if low.AttackPct >= high.AttackPct || low.StrengthPct >= high.StrengthPct || low.AgilityPct >= high.AgilityPct {
		t.Errorf("隨機最低 %d/%d/%d，隨機最高 %d/%d/%d，同名應受隨機影響",
			low.AttackPct, low.StrengthPct, low.AgilityPct, high.AttackPct, high.StrengthPct, high.AgilityPct)
	}
	if high.AttackPct-low.AttackPct != 45 {
		t.Errorf("名字與隨機各半，隨機差 90 應讓百分比差 45，實際差 %d", high.AttackPct-low.AttackPct)
	}
}
