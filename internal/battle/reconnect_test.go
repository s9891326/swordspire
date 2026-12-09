package battle

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/content"
)

const testWindow = 5

// reconnectRoom 建立重連時限為 testWindow 的單人房間；abandoned 在超過時限時收到值。
func reconnectRoom(t *testing.T) (r *Room, ticks chan time.Time, abandoned chan struct{}) {
	t.Helper()
	c := projectContent(t)
	c.Rules.ReconnectTicks = testWindow
	abandoned = make(chan struct{}, 4)
	hero := testHero(c, "rapier")
	hero.Abandon = func() { abandoned <- struct{}{} }
	r, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	r, ticks = run(t, r)
	return r, ticks, abandoned
}

// advance 推進 n 個 tick；房間在途中結束時停止。
func advance(t *testing.T, r *Room, ticks chan time.Time, n int) {
	t.Helper()
	for range n {
		select {
		case ticks <- time.Time{}:
		case <-r.Done():
			return
		}
	}
	if err := r.do(context.Background(), func() {}); err != nil && !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

func leave(t *testing.T, r *Room, s *Subscriber) bool {
	t.Helper()
	held, err := r.Leave(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return held
}

func TestReconnectWindow(t *testing.T) {
	tests := map[string]struct {
		away int
		want error
	}{
		"立即":        {0, nil},
		"最後一個 tick": {testWindow - 1, nil},
		// 全員離線超過時限：戰鬥中撤退，房間關閉。
		"剛超過":  {testWindow, ErrClosed},
		"超過很久": {testWindow * 3, ErrClosed},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			r, ticks, abandoned := reconnectRoom(t)
			s := join(t, r, content.StyleMixed)
			if !leave(t, r, s) {
				t.Fatal("戰鬥中離開應保留位置")
			}
			advance(t, r, ticks, tt.away)
			again, err := r.Join(context.Background(), PlayerID(0), content.StyleMixed)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Join = %v，want %v", err, tt.want)
			}
			wantAbandoned := 0
			if tt.want != nil {
				wantAbandoned = 1
			} else if got := snapshot(t, again); got.Tick != tt.away || got.You != PlayerID(0) {
				// 斷線期間戰鬥照常推進。
				t.Errorf("快照 tick = %d，you = %s", got.Tick, got.You)
			}
			if len(abandoned) != wantAbandoned {
				t.Errorf("通知 %d 次，want %d", len(abandoned), wantAbandoned)
			}
		})
	}
}

// 還有其他連線觀看同一個角色時不開始計算時限。
func TestReplacedSubscriberNotHeld(t *testing.T) {
	r, ticks, abandoned := reconnectRoom(t)
	old := join(t, r, content.StyleMixed)
	newer := join(t, r, content.StyleMixed)
	snapshot(t, newer)
	if leave(t, r, old) {
		t.Error("仍有訂閱者時不應保留位置")
	}
	advance(t, r, ticks, testWindow+1)
	if len(abandoned) != 0 {
		t.Error("不應通知超過時限")
	}
}

// 斷線期間打完一關：時限內仍可接回看到整備點，之後隊長可以決定下一步。
func TestReconnectAtRest(t *testing.T) {
	r, ticks, _ := reconnectRoom(t)
	watcher := join(t, r, content.StyleMixed)
	leave(t, r, watcher)
	for resting := false; !resting; {
		// 每次接回都重新開始計算時限，用它推進到打完一關。
		s := join(t, r, content.StyleMixed)
		resting = snapshot(t, s).Phase != string(PhaseFight)
		leave(t, r, s)
		if !resting {
			advance(t, r, ticks, 1)
		}
	}
	s := join(t, r, content.StyleMixed)
	if got := snapshot(t, s); got.Phase != string(PhaseRest) || got.Ended {
		t.Fatalf("快照 = %+v", got)
	}
	if m := receive(t, s); m.Type != TypeIntermission {
		t.Fatalf("接著收到 %+v，want 整備點", m)
	}
	if !leave(t, r, s) {
		t.Error("整備點離開時應保留位置")
	}
}

// 沒有人回來的房間在分出勝負且時限過後結束。
func TestAbandonedRoomCloses(t *testing.T) {
	r, ticks, abandoned := reconnectRoom(t)
	s := join(t, r, content.StyleMixed)
	leave(t, r, s)
	for i := 0; ; i++ {
		select {
		case ticks <- time.Time{}:
			if i > 100000 {
				t.Fatal("戰鬥沒有結束")
			}
			continue
		case <-r.Done():
		case <-time.After(waitLimit):
			t.Fatal("房間沒有結束")
		}
		break
	}
	select {
	case <-r.Over():
	default:
		t.Error("房間結束前應分出勝負")
	}
	if len(abandoned) != 1 {
		t.Errorf("通知 %d 次，want 1", len(abandoned))
	}
}
