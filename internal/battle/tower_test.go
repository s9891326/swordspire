package battle

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"testing"
)

// 第 1～15 層各自遇到設定的敵人；只有擊敗樓層 BOSS 才解鎖下一個起始層，
// 且整備點在最高層不能繼續。
func TestTowerFloors(t *testing.T) {
	c := towerContent(t)
	rec := &recorder{}
	hero := strongHero(c, rec.settle)
	hero.Attack = 100000
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(7, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, "mixed")
	snapshot(t, s)

	want := [][]string{
		{"灰脊狼"}, {"岩甲蟲"}, {"荊棘野豬"}, {"灰脊狼", "岩甲蟲"}, {"裂牙獸王"},
		{"沼鱗蜥"}, {"霧翼蝠"}, {"鏽鎧衛兵"}, {"沼鱗蜥", "霧翼蝠"}, {"蝕沼蜈后"},
		{"熔岩蠑螈"}, {"黑曜石像"}, {"灰燼獵犬", "灰燼獵犬"}, {"黑曜石像", "熔岩蠑螈"}, {"燼冠巨像"},
	}
	for floor := 1; floor <= len(want); floor++ {
		var names []string
		for _, f := range r.states() {
			if f.Team == monsterTeam {
				names = append(names, f.Name)
			}
		}
		if !slices.Equal(names, want[floor-1]) {
			t.Fatalf("第 %d 層的敵人 = %v，want %v", floor, names, want[floor-1])
		}
		_, im := toRest(t, r, ticks, s)
		if im.Cleared != floor {
			t.Fatalf("整備點 = %+v，want 第 %d 層", im, floor)
		}
		if floor == len(want) {
			if im.Next != 0 {
				t.Errorf("最高層的 Next = %d，want 0", im.Next)
			}
			break
		}
		if im.Next != floor+1 {
			t.Errorf("第 %d 層的 Next = %d", floor, im.Next)
		}
		tick(t, r, ticks, c.Rules.RestMinTicks)
		if err := r.Continue(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	tick(t, r, ticks, c.Rules.RestMinTicks)
	if err := r.Continue(context.Background()); !errors.Is(err, ErrTopFloor) {
		t.Errorf("最高層繼續 = %v，want ErrTopFloor", err)
	}

	for i, res := range rec.all() {
		want := 0
		if floor := i + 1; floor%5 == 0 { // 樓層 BOSS 的過關結算
			want = floor + 1
		}
		if res.UnlockFloor != want {
			t.Errorf("第 %d 次保存的 UnlockFloor = %d，want %d", i+1, res.UnlockFloor, want)
		}
	}
	if n := len(rec.all()); n != len(want) {
		t.Errorf("保存次數 = %d，want %d", n, len(want))
	}
}

// 從沒有內容的樓層出發會被拒絕。
func TestNewFloorWithoutContent(t *testing.T) {
	c := towerContent(t)
	_, err := New(c, []Hero{testHero(c, "rapier")}, rand.New(rand.NewPCG(1, 1)), WithFloor(16))
	if !errors.Is(err, ErrNoFloor) {
		t.Errorf("第 16 層 = %v，want ErrNoFloor", err)
	}
}
