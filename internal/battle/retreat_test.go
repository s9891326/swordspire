package battle

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// stalemateRoom 讓第一關之後的敵人打不倒、也打不倒角色，進入第二關後回傳。
// 本趟收穫設為 25 晶幣與 3 張狼皮。
func stalemateRoom(t *testing.T, c *content.Content, rec *recorder) (*Room, chan time.Time, *Subscriber) {
	t.Helper()
	room, err := New(c, []Hero{strongHero(c, rec.settle)}, rand.New(rand.NewPCG(5, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, content.StyleMixed)
	snapshot(t, s)
	toRest(t, r, ticks, s)

	tough := c.Monsters["gray_wolf"]
	tough.Stats.HP, tough.Stats.Attack = 1_000_000_000, 0
	c.Monsters["gray_wolf"] = tough
	err = r.call(context.Background(), func() {
		r.haul["p1"] = &combat.Haul{Coins: 25, Items: map[string]int{"wolf_pelt": 3}}
	})
	if err != nil {
		t.Fatal(err)
	}
	tick(t, r, ticks, c.Rules.RestMinTicks)
	if err := r.Continue(context.Background()); err != nil {
		t.Fatal(err)
	}
	drain(t, s)
	return r, ticks, s
}

// phaseOf 回傳房間目前的階段與撤退原因。
func phaseOf(t *testing.T, r *Room) (Phase, string) {
	t.Helper()
	var phase Phase
	var reason string
	if err := r.call(context.Background(), func() { phase, reason = r.phase, r.retreated }); err != nil {
		t.Fatal(err)
	}
	return phase, reason
}

// checkRetreat 確認撤退的保存：素材全帶回、晶幣保留一半，沒有經驗與過關。
func checkRetreat(t *testing.T, rec *recorder, end Update, reason string) {
	t.Helper()
	if !end.Ended || !end.Victory || end.Retreat != reason || end.Settlement == nil {
		t.Fatalf("撤退後 = %+v，want retreat %q", end, reason)
	}
	got := rec.all()
	last := got[len(got)-1]
	if last.Victory || last.Wiped || last.Cleared != 0 || last.Reward.Exp != 0 ||
		last.Reward.Coins != 12 || last.Reward.Items["wolf_pelt"] != 3 {
		t.Errorf("撤退的保存 = %+v，want 12 晶幣（25 的一半捨去）與 3 張狼皮", last)
	}
	if end.Settlement.LostCoins != 13 {
		t.Errorf("失去的晶幣 = %d，want 13", end.Settlement.LostCoins)
	}
}

// 關卡時限的邊界：進行滿 stage_time_limit tick 仍未分出勝負才撤退。
func TestStageTimeLimit(t *testing.T) {
	const limit = 40
	tests := map[string]struct {
		ticks   int
		retreat bool
	}{
		"差一個 tick":  {limit - 1, false},
		"剛好到":       {limit, true},
		"超過一個 tick": {limit + 1, true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c := projectContent(t)
			c.Rules.StageTimeLimit = limit
			rec := &recorder{}
			r, ticks, s := stalemateRoom(t, c, rec)
			var end Update
			for range tt.ticks {
				select {
				case ticks <- time.Time{}:
				case <-r.Over():
				}
				flush(t, r)
				if u := drain(t, s); u.Ended {
					end = u
				}
			}
			if !tt.retreat {
				if phase, reason := phaseOf(t, r); phase != PhaseFight || reason != "" {
					t.Fatalf("階段 = %s、撤退 = %q，want 仍在戰鬥", phase, reason)
				}
				return
			}
			checkRetreat(t, rec, end, RetreatTimeout)
		})
	}
}

// 戰鬥中隊長撤退：這趟立即結束，整備點不能撤退。
func TestRetreatOrder(t *testing.T) {
	c := projectContent(t)
	rec := &recorder{}
	r, ticks, s := stalemateRoom(t, c, rec)
	tick(t, r, ticks, 5)
	drain(t, s)
	if err := r.Retreat(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.Over():
	case <-time.After(waitLimit):
		t.Fatal("撤退後這趟沒有結束")
	}
	checkRetreat(t, rec, drain(t, s), RetreatOrder)
	if err := r.Retreat(context.Background()); !errors.Is(err, ErrNotFighting) {
		t.Errorf("結束後撤退 = %v，want ErrNotFighting", err)
	}
}

func TestRetreatAtRest(t *testing.T) {
	c := projectContent(t)
	room, err := New(c, []Hero{strongHero(c, nil)}, rand.New(rand.NewPCG(5, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, content.StyleMixed)
	snapshot(t, s)
	toRest(t, r, ticks, s)
	if err := r.Retreat(context.Background()); !errors.Is(err, ErrNotFighting) {
		t.Errorf("整備點撤退 = %v，want ErrNotFighting", err)
	}
}

// 戰鬥中全員離線超過重連時限：不等打完這一關，直接撤退並回收房間。
func TestDesertedFightRetreats(t *testing.T) {
	c := projectContent(t)
	c.Rules.ReconnectTicks = testWindow
	rec := &recorder{}
	r, ticks, s := stalemateRoom(t, c, rec)
	leave(t, r, s)
	advance(t, r, ticks, testWindow+1)
	select {
	case <-r.Done():
	case <-time.After(waitLimit):
		t.Fatal("房間沒有回收")
	}
	got := rec.all()
	last := got[len(got)-1]
	if last.Cleared != 0 || last.Reward.Coins != 12 || last.Reward.Items["wolf_pelt"] != 3 {
		t.Errorf("離線撤退的保存 = %+v", last)
	}
}
