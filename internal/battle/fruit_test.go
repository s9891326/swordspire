package battle

import (
	"context"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/combat"
)

// 噬人花苞（第 2 關）：打破果實會引來幼株，過關必得花苞硬萼（MON-05）。
func TestFlowerFruit(t *testing.T) {
	c := towerContent(t)
	const floor = 2
	broken := 0
	for seed := uint64(1); seed <= 10; seed++ {
		rec := &recorder{}
		hero := soloEarly[floor-1].hero(c, "spear")
		hero.Settle = rec.settle
		room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(seed, 1)), WithFloor(floor), WithInstant())
		if err != nil {
			t.Fatal(err)
		}
		sub := room.Subscribe(PlayerID(0), "mixed")
		room, _ = run(t, room)
		update, _ := awaitRest(t, sub)
		flush(t, room)
		if err := room.Return(context.Background()); err != nil {
			t.Fatal(err)
		}
		<-room.Over()

		parts, summoned := 0, 0
		for _, e := range room.events {
			switch e.Kind {
			case combat.EventPartBroken:
				parts++
			case combat.EventSummoned:
				summoned++
			}
		}
		if summoned != parts {
			t.Errorf("seed %d: 破壞 %d 次、召喚 %d 隻，應相同", seed, parts, summoned)
		}
		if parts == 0 {
			continue
		}
		broken++
		got := rec.all()
		if len(got) == 0 {
			t.Fatalf("seed %d: 沒有結算", seed)
		}
		if n := got[len(got)-1].Reward.Items["beetle_shell"]; n < 1 {
			t.Errorf("seed %d: 花苞硬萼 = %d，want 至少 1", seed, n)
		}
		var text strings.Builder
		for _, l := range update.Lines {
			text.WriteString(l.Text + "\n")
		}
		if !strings.Contains(text.String(), "[召喚 花苞幼株]") {
			t.Errorf("seed %d: 戰報沒有召喚幼株\n%s", seed, text.String())
		}
	}
	if broken == 0 {
		t.Error("10 場都沒有打破果實")
	}
}
