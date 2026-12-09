package battle

import (
	"context"
	"math/rand/v2"
	"sync"
	"testing"
	"time"
)

// 伺服器關閉時進行中的爬塔安全中止：先前各關的收穫入帳，進行中的關卡作廢（NFR-10）。
func TestAbortOnShutdown(t *testing.T) {
	tests := []struct {
		name    string
		cleared bool // 中止前先通過第一關
		next    bool // 中止前已進入下一關
	}{
		{"第一關戰鬥中", false, false},
		{"整備點", true, false},
		{"下一關戰鬥中", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := projectContent(t)
			rec := &recorder{}
			room, err := New(c, []Hero{strongHero(c, rec.settle)}, rand.New(rand.NewPCG(5, 1)))
			if err != nil {
				t.Fatal(err)
			}
			ticks := make(chan time.Time)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go room.Run(ctx, ticks)
			s := join(t, room, "mixed")
			if tt.cleared {
				toRest(t, room, ticks, s)
			}
			if tt.next {
				for range room.content.Rules.RestMinTicks {
					ticks <- time.Time{}
				}
				if err := room.Continue(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			before := len(rec.all())
			cancel()
			var last Update
			for m := range s.Messages() {
				if u, ok := m.Data.(Update); ok {
					last = u
				}
			}
			<-room.Done()
			select {
			case <-room.Over():
			default:
				t.Fatal("中止後這趟應該結束")
			}
			if !last.Ended || !last.Victory || last.Settlement == nil || !last.Settlement.Saved {
				t.Fatalf("最後的更新 = %+v", last)
			}
			got := rec.all()
			if len(got) != before+1 {
				t.Fatalf("中止時應保存一次：%+v", got)
			}
			final := got[len(got)-1]
			coins := 0
			if tt.cleared {
				coins = c.Monsters["gray_wolf"].Rewards.Coins
			}
			if final.Wiped || final.Reward.Coins != coins || final.Reward.Exp != 0 || len(final.Used) != 0 || final.Cleared != 0 {
				t.Errorf("中止時的保存 = %+v，want 晶幣 %d", final, coins)
			}
		})
	}
}

// 中止前武器已在進行中的關卡碎裂：作廢的關卡沒有獎勵，但碎裂照常保存，武器不會回到角色身上。
func TestAbortKeepsBrokenWeapon(t *testing.T) {
	c := projectContent(t)
	rec := &recorder{}
	hero := testHero(c, "rapier")
	hero.Settle = rec.settle
	hero.Weapon = &HeroWeapon{EquipmentID: 7, Name: "鐵製細劍", Durability: 1, MaxDurability: 1100, Attack: 8}
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(5, 1)))
	if err != nil {
		t.Fatal(err)
	}
	ticks := make(chan time.Time)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go room.Run(ctx, ticks)
	s := join(t, room, "mixed")
	broken := false
	for i := 0; i < 6000 && !broken; i++ {
		ticks <- time.Time{}
		flush(t, room)
		for len(s.ch) > 0 {
			u, ok := receive(t, s).Data.(Update)
			if !ok {
				continue
			}
			if u.Ended || u.Phase != string(PhaseFight) {
				t.Fatalf("武器碎裂前這一關就結束了：%+v", u)
			}
			if len(u.Fighters) > 0 && u.Fighters[0].Weapon != nil && u.Fighters[0].Weapon.Broken {
				broken = true
			}
		}
	}
	if !broken {
		t.Fatal("武器沒有碎裂")
	}
	cancel()
	for range s.Messages() {
	}
	<-room.Done()
	got := rec.all()
	if len(got) != 1 {
		t.Fatalf("中止時應保存一次：%+v", got)
	}
	final := got[0]
	if !final.Broken || final.EquipmentID != 7 || final.Wear != 1 || final.Reward.Coins != 0 || final.Reward.Exp != 0 || len(final.Used) != 0 || final.Hits != 0 {
		t.Errorf("中止時的保存 = %+v", final)
	}
}

type tickRecorder struct {
	mu    sync.Mutex
	count int
	worst time.Duration
}

func (o *tickRecorder) ObserveTick(d time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.count++
	o.worst = max(o.worst, d)
}

// 每個戰鬥 tick 回報一次處理時間，結算存檔的時間不算在內。
func TestObserverExcludesSettlement(t *testing.T) {
	const slow = 500 * time.Millisecond
	for _, instant := range []bool{false, true} {
		c := projectContent(t)
		rec := &recorder{}
		hero := strongHero(c, func(ctx context.Context, r Result) (Settlement, error) {
			time.Sleep(slow)
			return rec.settle(ctx, r)
		})
		observed := &tickRecorder{}
		opts := []Option{WithObserver(observed)}
		if instant {
			opts = append(opts, WithInstant())
		}
		room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(5, 1)), opts...)
		if err != nil {
			t.Fatal(err)
		}
		s := room.Subscribe(PlayerID(0), "mixed")
		r, ticks := run(t, room)
		if instant {
			awaitRest(t, s)
		} else {
			toRest(t, r, ticks, s)
		}
		flush(t, r)
		observed.mu.Lock()
		if observed.count == 0 || observed.worst >= slow {
			t.Errorf("instant=%v：%d 個 tick，最久 %v", instant, observed.count, observed.worst)
		}
		observed.mu.Unlock()
	}
}
