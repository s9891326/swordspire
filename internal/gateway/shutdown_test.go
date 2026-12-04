package gateway

import (
	"encoding/json"
	"testing"

	"github.com/coder/websocket"

	"github.com/s9891326/swordspire/internal/battle"
)

// 關閉閘道時，進行中的爬塔先結算，客戶端收到結束訊息後才被中斷（NFR-10）。
func TestCloseAbortsRun(t *testing.T) {
	c := projectContent(t)
	characters := newFakeCharacters(c)
	g, url := serveWith(t, c, characters, slowTicks)
	client := dial(t, url)
	client.send(`{"type":"battle.start","seq":1,"data":{}}`)
	client.snapshot()

	closed := make(chan struct{})
	go func() {
		g.Close()
		close(closed)
	}()

	m := client.receive()
	var end battle.Update
	if err := json.Unmarshal(m.Data, &end); err != nil || m.Type != battle.TypeEvents {
		t.Fatalf("收到 %s %s（%v）", m.Type, m.Data, err)
	}
	if !end.Ended || !end.Victory || end.Settlement == nil || !end.Settlement.Saved {
		t.Fatalf("結束訊息 = %+v", end)
	}
	client.wantClose(websocket.StatusGoingAway)
	<-closed
	if gains := characters.settled(); len(gains) != 1 || gains[0].Record.Wipes != 0 {
		t.Errorf("結算 = %+v", gains)
	}
}
