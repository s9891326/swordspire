package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/party"
)

// loadRecorder 保留每個 tick 的處理時間以計算精確的百分位數。
type loadRecorder struct {
	noMetrics
	measuring atomic.Bool

	mu    sync.Mutex
	ticks []time.Duration
}

func (r *loadRecorder) ObserveTick(d time.Duration) {
	if !r.measuring.Load() {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ticks = append(r.ticks, d)
}

// TestLoad 是 NFR-06 的壓力測試：100 個房間、每房 6 條連線，逐 tick 戰鬥，tick 處理 p99 低於 20ms。
// 客戶端與伺服器在同一個程序。耗時且受機器影響，設定 SWORDSPIRE_LOADTEST=1 才執行（task load）。
func TestLoad(t *testing.T) {
	if os.Getenv("SWORDSPIRE_LOADTEST") == "" {
		t.Skip("未設定 SWORDSPIRE_LOADTEST")
	}
	const (
		rooms    = 100
		size     = party.MaxMembers
		duration = 30 * time.Second
		target   = 20 * time.Millisecond
	)
	// 讓戰鬥在量測期間不會結束：雙方生命值都極高。
	c := projectContent(t)
	for id, m := range c.Monsters {
		m.Stats.HP = 100_000_000
		c.Monsters[id] = m
	}
	characters := newFakeCharacters(c)
	characters.sheet.Stats.HP = 100_000_000
	recorder := &loadRecorder{}
	_, url := serveWith(t, c, characters, Options{Live: true, Rate: 1000, Burst: 1000, Metrics: recorder})

	ctx, cancel := context.WithTimeout(context.Background(), duration+2*time.Minute)
	defer cancel()
	var received atomic.Int64
	var dropped atomic.Int64
	var finishing atomic.Bool
	var readers sync.WaitGroup
	// connect 建立一條持續讀取的連線；隊伍狀態送進 states，其他訊息只計數。
	connect := func() (*websocket.Conn, <-chan party.State) {
		conn, _, err := websocket.Dial(ctx, url, withToken(newToken()))
		if err != nil {
			t.Fatal(err)
		}
		conn.SetReadLimit(1 << 22)
		t.Cleanup(func() { _ = conn.CloseNow() })
		states := make(chan party.State, 64)
		readers.Go(func() {
			for {
				_, data, err := conn.Read(ctx)
				if err != nil {
					if !finishing.Load() {
						dropped.Add(1)
					}
					return
				}
				var m message
				if json.Unmarshal(data, &m) != nil {
					continue
				}
				switch m.Type {
				case typePartyState:
					var s party.State
					if json.Unmarshal(m.Data, &s) == nil {
						select {
						case states <- s:
						default:
						}
					}
				case battle.TypeEvents:
					received.Add(1)
				case typeError:
					t.Errorf("伺服器錯誤：%s", m.Data)
				}
			}
		})
		return conn, states
	}
	send := func(conn *websocket.Conn, text string) {
		if err := conn.Write(ctx, websocket.MessageText, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	await := func(states <-chan party.State, ok func(*party.Party) bool) *party.Party {
		for {
			select {
			case s := <-states:
				if s.Party != nil && ok(s.Party) {
					return s.Party
				}
			case <-ctx.Done():
				t.Fatal("等不到隊伍狀態")
			}
		}
	}

	for range rooms {
		leader, leaderStates := connect()
		send(leader, `{"type":"party.create","seq":1,"data":{"public":false}}`)
		code := await(leaderStates, func(*party.Party) bool { return true }).Code
		conns := []*websocket.Conn{leader}
		for range size - 1 {
			member, _ := connect()
			send(member, fmt.Sprintf(`{"type":"party.join","seq":1,"data":{"code":%q}}`, code))
			conns = append(conns, member)
		}
		await(leaderStates, func(v *party.Party) bool { return len(v.Members) == size })
		for _, conn := range conns {
			send(conn, `{"type":"party.ready","seq":2,"data":{"ready":true}}`)
		}
		await(leaderStates, func(v *party.Party) bool {
			return !slices.ContainsFunc(v.Members, func(m party.Member) bool { return !m.Ready })
		})
		send(leader, `{"type":"party.depart","seq":3,"data":{}}`)
		await(leaderStates, func(v *party.Party) bool { return v.InBattle })
	}

	before := received.Load()
	recorder.measuring.Store(true)
	time.Sleep(duration)
	recorder.measuring.Store(false)
	messages := received.Load() - before
	finishing.Store(true)

	recorder.mu.Lock()
	ticks := slices.Clone(recorder.ticks)
	recorder.mu.Unlock()
	slices.Sort(ticks)
	if len(ticks) == 0 {
		t.Fatal("沒有量到任何 tick")
	}
	percentile := func(p int) time.Duration { return ticks[(len(ticks)-1)*p/100] }
	expected := rooms * int(duration/battle.TickInterval)
	t.Logf("房間 %d、連線 %d、量測 %v：tick %d 個（理論 %d），p50 %v、p99 %v、最大 %v；客戶端收到戰鬥訊息 %d 則",
		rooms, rooms*size, duration, len(ticks), expected, percentile(50), percentile(99), ticks[len(ticks)-1], messages)
	if p := percentile(99); p >= target {
		t.Errorf("p99 = %v，要低於 %v", p, target)
	}
	if len(ticks) < expected*9/10 {
		t.Errorf("tick 只推進 %d 個，應接近 %d", len(ticks), expected)
	}
	if messages == 0 {
		t.Error("客戶端沒有收到戰鬥訊息")
	}
	if n := dropped.Load(); n != 0 {
		t.Errorf("%d 條連線中斷", n)
	}
}
