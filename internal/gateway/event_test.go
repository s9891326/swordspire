package gateway

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
)

var (
	eventDay    = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	ordinaryDay = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
)

// eventOptions 是用可調整時鐘的測試選項。
func eventOptions(start time.Time) (Options, func(time.Time)) {
	var now atomic.Pointer[time.Time]
	set := func(t time.Time) { now.Store(&t) }
	set(start)
	opts := slowTicks
	opts.Now = func() time.Time { return *now.Load() }
	return opts, set
}

func catalogEvent(t *testing.T, g *Gateway) *battle.StagePreview {
	t.Helper()
	w := httptest.NewRecorder()
	g.ServeCatalog(w, httptest.NewRequest("GET", "/", nil))
	var out catalog
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Event
}

// 活動期間外沒有入口，伺服器也拒絕挑戰（MON-07）。
func TestEventBossClosed(t *testing.T) {
	opts, set := eventOptions(ordinaryDay)
	g, url := serve(t, opts)
	if got := catalogEvent(t, g); got != nil {
		t.Errorf("期間外的 catalog event = %+v", got)
	}
	c := dial(t, url)
	c.send(`{"type":"battle.start","seq":1,"data":{"event":true}}`)
	c.wantError(1, codeEventClosed)
	c.send(`{"type":"party.create","seq":2,"data":{}}`)
	if floors := c.partyState().Party.Floors; slices.Contains(floors, content.EventFloor) {
		t.Errorf("期間外可選的目的地 = %v", floors)
	}
	c.send(fmt.Sprintf(`{"type":"party.floor","seq":3,"data":{"floor":%d}}`, content.EventFloor))
	c.wantError(3, "floor_locked")

	set(eventDay)
	got := catalogEvent(t, g)
	if got == nil || got.Floor != content.EventFloor || len(got.Monsters) != 1 || got.Monsters[0].Name != "霜夜背誓者" ||
		!slices.Contains(got.Monsters[0].Drops, "霜誓結晶") {
		t.Errorf("期間內的 catalog event = %+v", got)
	}
}

func TestEventBossSoloStart(t *testing.T) {
	opts, _ := eventOptions(eventDay)
	_, url := serve(t, opts)
	c := dial(t, url)
	c.send(`{"type":"battle.start","seq":1,"data":{"event":true}}`)
	if got := c.snapshot(); got.Floor != content.EventFloor || got.Fighters[len(got.Fighters)-1].Name != "霜夜背誓者" {
		t.Errorf("快照 = %+v", got.Update)
	}
}

// 隊長選擇活動挑戰後出發；活動結束後即使先前選好了也無法出發。
func TestEventBossParty(t *testing.T) {
	opts, set := eventOptions(eventDay)
	_, url := serve(t, opts)
	leader, member := dial(t, url), dial(t, url)
	formParty(t, leader, member)
	leader.send(fmt.Sprintf(`{"type":"party.floor","seq":3,"data":{"floor":%d}}`, content.EventFloor))
	if got := leader.partyState().Party.Floor; got != content.EventFloor {
		t.Fatalf("目的地 = %d", got)
	}
	member.partyState()
	for _, c := range []*client{leader, member} {
		c.send(`{"type":"party.ready","seq":4,"data":{"ready":true}}`)
		leader.partyState()
		member.partyState()
	}

	set(ordinaryDay)
	leader.send(`{"type":"party.depart","seq":5,"data":{}}`)
	leader.wantError(5, codeEventClosed)

	set(eventDay)
	// 被拒絕的出發不清除準備狀態。
	leader.send(`{"type":"party.depart","seq":6,"data":{}}`)
	for _, c := range []*client{leader, member} {
		if _, snap := c.departure(); snap.Floor != content.EventFloor {
			t.Errorf("floor = %d", snap.Floor)
		}
	}
}
