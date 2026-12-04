package battle

import (
	"context"
	"errors"
	"maps"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/content"
)

// hurtRoom 建立一趟一擊過關、進整備點時固定踩陷阱扣一半 HP 的爬塔。
func hurtRoom(t *testing.T, potions, refill int, rc *recorder) (*Room, chan time.Time, *Subscriber, int) {
	t.Helper()
	c := projectContent(t)
	c.Rules.RestMinTicks = 0
	c.Rules.StageEventChance = 1
	c.Events = map[string]content.StageEvent{"pit": {ID: "pit", Name: "陷阱", Kind: content.EventTrap, Line: "踩空了", Weight: 1, HPRatio: 0.7}}
	hero := strongHero(c, rc.settle)
	hero.Items = map[string]int{"healing_potion": potions, "antidote": 1}
	hero.Refill = refill
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, content.StyleMixed)
	snapshot(t, s)
	return r, ticks, s, hero.HP
}

// 整備點喝藥回復最大 HP 的 40%，重送與 HP 已滿時拒絕，喝掉的藥水在下一次結算扣一次。
func TestDrinkAtRest(t *testing.T) {
	ctx := context.Background()
	rc := &recorder{}
	r, ticks, s, maxHP := hurtRoom(t, 3, 0, rc)
	if err := r.Drink(ctx, PlayerID(0), 3); !errors.Is(err, ErrNotResting) {
		t.Fatalf("戰鬥中喝藥 = %v", err)
	}
	u, im := toRest(t, r, ticks, s)
	before := u.Fighters[0].HP
	if im.Potions != 3 || before >= maxHP {
		t.Fatalf("藥水 %d、HP %d/%d", im.Potions, before, maxHP)
	}
	tick(t, r, ticks, 1)
	drain(t, s)

	if err := r.Drink(ctx, PlayerID(0), 3); err != nil {
		t.Fatal(err)
	}
	after := receive(t, s).Data.(Update)
	rest := receive(t, s).Data.(Intermission)
	want := min(maxHP, before+share(maxHP, 0.4))
	if after.Fighters[0].HP != want || rest.Potions != 2 {
		t.Fatalf("喝藥後 HP %d（要 %d）、藥水 %d", after.Fighters[0].HP, want, rest.Potions)
	}
	if len(after.Lines) != 1 || !strings.Contains(after.Lines[0].Text, "回復藥水 +") {
		t.Fatalf("戰報 = %+v", after.Lines)
	}
	if err := r.Drink(ctx, PlayerID(0), 3); !errors.Is(err, ErrPotionChanged) {
		t.Fatalf("重送 = %v", err)
	}
	if err := r.Drink(ctx, PlayerID(0), 2); err != nil {
		t.Fatal(err)
	}
	if err := r.Drink(ctx, PlayerID(0), 1); !errors.Is(err, ErrFullHP) {
		t.Fatalf("滿血喝藥 = %v", err)
	}
	if err := r.Drink(ctx, "p9", 1); !errors.Is(err, ErrNoPlayer) {
		t.Fatalf("不存在的角色 = %v", err)
	}

	saved := len(rc.all())
	if err := r.Return(ctx); err != nil {
		t.Fatal(err)
	}
	results := rc.all()
	if len(results) != saved+1 || !maps.Equal(results[saved].Used, map[string]int{"healing_potion": 2}) {
		t.Fatalf("回城結算 = %+v", results[saved:])
	}
}

// 過關結算扣除上一個整備點喝掉的藥水，之後回城不再重複扣。
func TestDrunkSettledOnce(t *testing.T) {
	ctx := context.Background()
	rc := &recorder{}
	r, ticks, s, _ := hurtRoom(t, 1, 0, rc)
	toRest(t, r, ticks, s)
	if err := r.Drink(ctx, PlayerID(0), 1); err != nil {
		t.Fatal(err)
	}
	if err := r.Drink(ctx, PlayerID(0), 1); !errors.Is(err, ErrNoPotion) {
		t.Fatalf("沒有藥水 = %v", err)
	}
	drain(t, s)
	if err := r.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	toRest(t, r, ticks, s)
	if err := r.Return(ctx); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, result := range rc.all() {
		total += result.Used["healing_potion"]
	}
	if got := rc.all(); total != 1 || got[1].Used["healing_potion"] != 1 {
		t.Fatalf("結算 = %+v", got)
	}
}

// 自動補給在進整備點時喝到達到門檻或藥水用完；門檻只接受內容定義的值。
func TestAutoRefill(t *testing.T) {
	tests := []struct {
		name            string
		potions, refill int
		wantLeft        int
	}{
		{"關閉", 5, 0, 5},
		{"補到門檻", 5, 50, 4},
		{"高門檻多喝", 5, 90, 3},
		{"藥水用完", 1, 90, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, ticks, s, _ := hurtRoom(t, tt.potions, tt.refill, &recorder{})
			_, im := toRest(t, r, ticks, s)
			if im.Potions != tt.wantLeft {
				t.Fatalf("剩 %d 瓶，要 %d", im.Potions, tt.wantLeft)
			}
			if err := r.SetRefill(context.Background(), PlayerID(0), 33); !errors.Is(err, ErrBadRefill) {
				t.Fatalf("未知門檻 = %v", err)
			}
		})
	}
}

// 變更的門檻在下一次進整備點時生效。
func TestSetRefillAppliesNextRest(t *testing.T) {
	ctx := context.Background()
	r, ticks, s, _ := hurtRoom(t, 5, 0, &recorder{})
	if err := r.SetRefill(ctx, PlayerID(0), 90); err != nil {
		t.Fatal(err)
	}
	if _, im := toRest(t, r, ticks, s); im.Potions >= 5 {
		t.Fatalf("沒有自動補給：%d", im.Potions)
	}
}
