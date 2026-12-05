package battle

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// 一層 100 關可以一路打到頂：敵人依輪替表出場，只有 BOSS 關解鎖起始關（第 50 關另外開放
// 第 2 層），最後一關的整備點不能繼續。
func TestTowerStages(t *testing.T) {
	c := towerContent(t)
	c.Rules.Tower.Rare = nil // 下面逐關比對固定的敵人
	rec := &recorder{}
	hero := strongHero(c, rec.settle)
	hero.Attack, hero.Defense, hero.HP = 10_000_000, 10_000_000, 10_000_000
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(7, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, "mixed")
	snapshot(t, s)

	first := map[int][]string{
		1: {"灰脊狼"}, 4: {"灰脊狼", "噬人花苞"}, 8: {"狂鬃山豬"}, 9: {"灰脊狼"},
		10: {"赤斧犬人王"}, 11: {"沼鱗蜥", "霧翼蝠"}, 20: {"骸鐮蜈王"}, 30: {"赤斧犬人王"},
	}
	for stage := 1; stage <= 100; stage++ {
		if want, ok := first[stage]; ok {
			if got := enemies(r); !slices.Equal(got, want) {
				t.Fatalf("第 %d 關的敵人 = %v，want %v", stage, got, want)
			}
		}
		_, im := toRest(t, r, ticks, s)
		want := stage + 1
		if stage == 100 {
			want = 0
		}
		if im.Cleared != stage || im.Next != want {
			t.Fatalf("整備點 = %+v，want 通過第 %d 關、下一關 %d", im, stage, want)
		}
		tick(t, r, ticks, c.Rules.RestMinTicks)
		err := r.Continue(context.Background())
		if stage == 100 {
			if !errors.Is(err, ErrTopFloor) {
				t.Errorf("最後一關繼續 = %v，want ErrTopFloor", err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
	}

	results := rec.all()
	if len(results) != 100 {
		t.Fatalf("保存次數 = %d，want 100", len(results))
	}
	for i, res := range results {
		stage := i + 1
		var want []int
		if stage%10 == 0 && stage < 100 {
			want = []int{stage + 1}
		}
		if stage == 50 {
			want = append(want, 101)
		}
		if !slices.Equal(res.Unlocks, want) {
			t.Errorf("第 %d 關的 Unlocks = %v，want %v", stage, res.Unlocks, want)
		}
	}
}

// 層與關的倍率作用在怪物的 HP、攻擊與過關的經驗、晶幣。
func TestStageScaling(t *testing.T) {
	c := towerContent(t)
	for _, tc := range []struct {
		stage   int
		monster string
		hp, exp float64 // 相對於資料檔的倍率
	}{
		{1, "gray_wolf", 1, 1},
		{9, "gray_wolf", 1.24, 1.24},
		{101, "ember_newt", 1.7, 3},
		{103, "ash_hound", 1.7306, 3.18},
	} {
		def := c.Monsters[tc.monster]
		rec := &recorder{}
		hero := strongHero(c, rec.settle)
		hero.Attack, hero.Defense, hero.HP = 10_000_000, 10_000_000, 10_000_000
		room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(7, 1)), WithFloor(tc.stage))
		if err != nil {
			t.Fatal(err)
		}
		count := len(room.opponents)
		if got, want := room.fighters[1].MaxHP, int(math.Round(float64(def.Stats.HP)*tc.hp)); got != want {
			t.Errorf("第 %d 關 HP = %d，want %d", tc.stage, got, want)
		}
		if got, want := room.fighters[1].Attack, int(math.Round(float64(def.Stats.Attack)*tc.hp)); got != want {
			t.Errorf("第 %d 關攻擊 = %d，want %d", tc.stage, got, want)
		}
		r, ticks := run(t, room)
		s := join(t, r, "mixed")
		snapshot(t, s)
		toRest(t, r, ticks, s)
		if got, want := rec.all()[0].Reward.Exp, count*int(math.Round(float64(def.Rewards.Exp)*tc.exp)); got != want {
			t.Errorf("第 %d 關經驗 = %d，want %d", tc.stage, got, want)
		}
	}
}

// enemies 是目前這一關敵人的名稱，依進場順序。
func enemies(r *Room) []string {
	var names []string
	_ = r.call(context.Background(), func() {
		for _, f := range r.states() {
			if f.Team == monsterTeam {
				names = append(names, f.Name)
			}
		}
	})
	return names
}

// 超出塔的關會被拒絕。
func TestNewStageWithoutContent(t *testing.T) {
	c := towerContent(t)
	_, err := New(c, []Hero{testHero(c, "rapier")}, rand.New(rand.NewPCG(1, 1)), WithFloor(201))
	if !errors.Is(err, ErrNoFloor) {
		t.Errorf("第 201 關 = %v，want ErrNoFloor", err)
	}
}
