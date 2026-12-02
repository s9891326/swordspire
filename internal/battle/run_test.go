package battle

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// strongHero 一擊就能打倒灰脊狼，用來穩定地連續過關。
func strongHero(c *content.Content, save Settle) Hero {
	hero := testHero(c, "rapier")
	hero.Attack = 2000
	hero.Settle = save
	return hero
}

// recorder 記錄每次保存的結果。
type recorder struct {
	mu      sync.Mutex
	results []Result
}

func (rc *recorder) settle(_ context.Context, r Result) (Settlement, error) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	rc.results = append(rc.results, r)
	return Settlement{Exp: r.Reward.Exp, Coins: r.Reward.Coins, Level: 1}, nil
}

func (rc *recorder) all() []Result {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return append([]Result(nil), rc.results...)
}

// toRest 推進到整備點，回傳進入整備點的更新與整備點訊息。
func toRest(t *testing.T, r *Room, ticks chan time.Time, s *Subscriber) (Update, Intermission) {
	t.Helper()
	var last Update
	for range 6000 {
		ticks <- time.Time{}
		flush(t, r)
		for len(s.ch) > 0 {
			m := receive(t, s)
			switch d := m.Data.(type) {
			case Update:
				last = d
			case Intermission:
				return last, d
			}
		}
	}
	t.Fatal("沒有進入整備點")
	return Update{}, Intermission{}
}

func tick(t *testing.T, r *Room, ticks chan time.Time, n int) {
	t.Helper()
	for range n {
		ticks <- time.Time{}
	}
	flush(t, r)
}

// drain 讀完目前的訊息，回傳最後一則更新。
func drain(t *testing.T, s *Subscriber) Update {
	t.Helper()
	var last Update
	for len(s.ch) > 0 {
		if u, ok := receive(t, s).Data.(Update); ok {
			last = u
		}
	}
	return last
}

func TestRestPoint(t *testing.T) {
	c := projectContent(t)
	rec := &recorder{}
	hero := strongHero(c, rec.settle)
	hero.Items = map[string]int{"healing_potion": 3}
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(5, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, content.StyleMixed)
	snapshot(t, s)
	wolf := c.Monsters["gray_wolf"]

	rest, im := toRest(t, r, ticks, s)
	if rest.Phase != string(PhaseRest) || rest.Ended || rest.Floor != 1 || im.Cleared != 1 || im.Next != 2 {
		t.Fatalf("整備點 = %+v %+v", rest, im)
	}
	if im.Haul.Coins != wolf.Rewards.Coins {
		t.Errorf("本趟收穫 = %+v，want %d 晶幣", im.Haul, wolf.Rewards.Coins)
	}
	// 經驗過關就入帳，晶幣留在收穫裡等回城。
	if got := rec.all(); len(got) != 1 || got[0].Reward.Exp != wolf.Rewards.Exp || got[0].Reward.Coins != 0 {
		t.Fatalf("過關的保存 = %+v", got)
	}
	select {
	case <-r.Over():
		t.Fatal("整備點不該結束這趟")
	default:
	}

	// 停留不足時不能繼續。
	ctx := context.Background()
	if err := r.Continue(ctx); !errors.Is(err, ErrTooSoon) {
		t.Errorf("太早繼續 = %v，want ErrTooSoon", err)
	}
	tick(t, r, ticks, c.Rules.RestMinTicks)

	// 整備點可以改模式，但至少要有一人自動戰鬥。
	if err := r.SetMode(ctx, PlayerID(0), combat.ModeDefend); !errors.Is(err, ErrNoAttacker) {
		t.Errorf("全員自動防禦 = %v，want ErrNoAttacker", err)
	}
	if err := r.SetMode(ctx, PlayerID(0), "other"); !errors.Is(err, ErrBadMode) {
		t.Errorf("未知模式 = %v，want ErrBadMode", err)
	}
	if err := r.SetMode(ctx, "p9", combat.ModeAttack); !errors.Is(err, ErrNoPlayer) {
		t.Errorf("沒有的角色 = %v，want ErrNoPlayer", err)
	}
	if err := r.SetMode(ctx, PlayerID(0), combat.ModeAttack); err != nil {
		t.Errorf("改模式: %v", err)
	}
	drain(t, s)

	if err := r.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	next := drain(t, s)
	if next.Phase != string(PhaseFight) || next.Floor != 2 || next.Tick != rest.Tick+c.Rules.RestMinTicks {
		t.Fatalf("繼續後 = phase %s floor %d tick %d", next.Phase, next.Floor, next.Tick)
	}
	// HP 與 SP 帶到下一關，不回滿；敵人是新的。
	if next.Fighters[0].HP != rest.Fighters[0].HP || next.Fighters[0].SP != rest.Fighters[0].SP {
		t.Errorf("帶入的 HP/SP = %d/%d，want %d/%d", next.Fighters[0].HP, next.Fighters[0].SP, rest.Fighters[0].HP, rest.Fighters[0].SP)
	}
	if next.Fighters[1].HP != next.Fighters[1].MaxHP {
		t.Errorf("新的敵人 HP = %d", next.Fighters[1].HP)
	}
	if err := r.Continue(ctx); !errors.Is(err, ErrNotResting) {
		t.Errorf("戰鬥中繼續 = %v，want ErrNotResting", err)
	}
	if err := r.SetMode(ctx, PlayerID(0), combat.ModeAttack); !errors.Is(err, ErrNotResting) {
		t.Errorf("戰鬥中改模式 = %v，want ErrNotResting", err)
	}
	if err := r.Return(ctx); !errors.Is(err, ErrNotResting) {
		t.Errorf("戰鬥中回城 = %v，want ErrNotResting", err)
	}

	// 第二關過關後回城：兩關的收穫一次帶回；回城不受停留時間限制。
	_, im = toRest(t, r, ticks, s)
	if im.Cleared != 2 || im.Haul.Coins != 2*wolf.Rewards.Coins {
		t.Fatalf("第二關的整備點 = %+v", im)
	}
	if err := r.Return(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.Over():
	default:
		t.Fatal("回城後應結束這趟")
	}
	end := drain(t, s)
	if !end.Ended || !end.Victory || end.Phase != string(PhaseOver) {
		t.Fatalf("回城後 = %+v", end)
	}
	got := rec.all()
	if len(got) != 3 {
		t.Fatalf("保存 %d 次，want 3（兩關加回城）", len(got))
	}
	if back := got[2]; back.Reward.Coins != 2*wolf.Rewards.Coins || back.Reward.Exp != 0 {
		t.Errorf("回城帶回 = %+v", back.Reward)
	}
	if end.Settlement == nil || !end.Settlement.Saved || end.Settlement.Exp != 2*wolf.Rewards.Exp || end.Settlement.Coins != 2*wolf.Rewards.Coins {
		t.Errorf("整趟的結算 = %+v", end.Settlement)
	}
	if err := r.Continue(ctx); !errors.Is(err, ErrNotResting) {
		t.Errorf("回城後繼續 = %v，want ErrNotResting", err)
	}
}

// 全滅：失去本趟全部素材與一半晶幣（捨去小數），經驗保留。
func TestWipeLosesHaul(t *testing.T) {
	c := projectContent(t)
	def := c.Monsters["gray_wolf"]
	rec := &recorder{}
	room, err := New(c, []Hero{strongHero(c, rec.settle)}, rand.New(rand.NewPCG(5, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, content.StyleMixed)
	snapshot(t, s)
	toRest(t, r, ticks, s)

	// 下一關的敵人打不倒，角色只剩 1 HP。
	tough := def
	tough.Stats.HP = 1_000_000
	for _, m := range tough.Moves {
		sk := c.Skills[m.SkillID]
		sk.Interruptible = false
		c.Skills[m.SkillID] = sk
	}
	c.Monsters["gray_wolf"] = tough
	err = r.call(context.Background(), func() {
		r.haul["p1"] = &combat.Haul{Coins: 25, Items: map[string]int{"wolf_pelt": 3}}
		r.carry["p1"] = combat.Vitals{HP: 1, SP: 0}
	})
	if err != nil {
		t.Fatal(err)
	}
	tick(t, r, ticks, c.Rules.RestMinTicks)
	if err := r.Continue(context.Background()); err != nil {
		t.Fatal(err)
	}
	var end Update
	for range 6000 {
		ticks <- time.Time{}
		flush(t, r)
		if u := drain(t, s); u.Ended {
			end = u
			break
		}
	}
	if !end.Ended || end.Victory || end.Settlement == nil {
		t.Fatalf("全滅後 = %+v", end)
	}
	got := rec.all()
	wipe := got[len(got)-1]
	if wipe.Victory || wipe.Reward.Coins != 12 || len(wipe.Reward.Items) != 0 || wipe.Reward.Exp != 0 {
		t.Errorf("全滅的保存 = %+v，want 一半晶幣（25 捨去為 12）且沒有素材", wipe)
	}
	if end.Settlement.Exp != def.Rewards.Exp { // 只有第一關的經驗
		t.Errorf("經驗 = %d，want %d", end.Settlement.Exp, def.Rewards.Exp)
	}
	if end.Settlement.LostCoins != 13 || len(end.Settlement.LostItems) != 1 || end.Settlement.LostItems[0].Quantity != 3 {
		t.Errorf("失去的收穫 = %+v", end.Settlement)
	}
}

// 所有人離線超過重連時限後，打完目前關卡即自動回城，房間回收。
func TestAllOfflineReturnsAfterStage(t *testing.T) {
	c := projectContent(t)
	rec := &recorder{}
	abandoned := make(chan struct{}, 1)
	hero := strongHero(c, rec.settle)
	hero.Abandon = func() { abandoned <- struct{}{} }
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(5, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	// 從來沒有人連線：重連時限過後，第一關打完就直接回城。
	for range c.Rules.ReconnectTicks + 50 {
		select {
		case ticks <- time.Time{}:
		case <-r.Done():
		}
	}
	select {
	case <-r.Done():
	case <-time.After(waitLimit):
		t.Fatal("房間沒有回收")
	}
	select {
	case <-abandoned:
	default:
		t.Error("沒有通知超過時限")
	}
	got := rec.all()
	if len(got) != 2 || got[1].Reward.Coins != c.Monsters["gray_wolf"].Rewards.Coins {
		t.Errorf("自動回城的保存 = %+v", got)
	}
}
