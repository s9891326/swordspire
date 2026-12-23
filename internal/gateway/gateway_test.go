package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
)

const waitLimit = 20 * time.Second

// 測試中不受限流影響的設定。
var fast = Options{TickInterval: time.Millisecond, Rate: 1000, Burst: 1000, Live: true}

// slowTicks 讓戰鬥在測試期間不會結束。
var slowTicks = Options{TickInterval: time.Hour, Rate: 1000, Burst: 1000, Live: true}

type client struct {
	t    *testing.T
	ctx  context.Context
	conn *websocket.Conn
	// autoReturn 讓客戶端在整備點自動回城；隊員（不是隊長）不可使用。
	autoReturn bool
	// held 是已讀取但留給之後的訊息，依收到的順序。
	held []message
}

type message struct {
	Type string          `json:"type"`
	Seq  int64           `json:"seq"`
	Data json.RawMessage `json:"data"`
}

func serve(t *testing.T, opts Options) (*Gateway, string) {
	t.Helper()
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	return serveWith(t, c, newFakeCharacters(c), opts)
}

func serveWith(t *testing.T, c *content.Content, characters Characters, opts Options) (*Gateway, string) {
	t.Helper()
	// 閘道以隨機種子建房：拿掉稀有怪，參戰者與收穫才固定。改副本，不動呼叫端的內容。
	quiet := *c
	quiet.Rules.Tower.Rare = nil
	g := New(&quiet, newFakeAuth(), characters, opts)
	srv := httptest.NewServer(g)
	t.Cleanup(func() {
		g.Close()
		srv.Close()
	})
	return g, srv.URL
}

func dial(t *testing.T, url string) *client {
	t.Helper()
	return dialAs(t, url, newToken())
}

func dialAs(t *testing.T, url, token string) *client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, url, withToken(token))
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(1 << 20)
	t.Cleanup(func() { _ = conn.CloseNow() })
	return &client{t: t, ctx: ctx, conn: conn, autoReturn: true}
}

func (c *client) send(text string) {
	c.t.Helper()
	if err := c.conn.Write(c.ctx, websocket.MessageText, []byte(text)); err != nil {
		c.t.Fatal(err)
	}
}

// next 回傳下一則訊息，不做任何處理。
func (c *client) next() message {
	c.t.Helper()
	if len(c.held) > 0 {
		m := c.held[0]
		c.held = c.held[1:]
		return m
	}
	_, data, err := c.conn.Read(c.ctx)
	if err != nil {
		c.t.Fatal(err)
	}
	var m message
	if err := json.Unmarshal(data, &m); err != nil {
		c.t.Fatal(err)
	}
	return m
}

func (c *client) receive() message {
	c.t.Helper()
	for {
		m := c.next()
		// 整備點訊息由 receive 處理：隊長（或單人）立刻回城，讓只關心一關的測試能走到這趟結束。
		if m.Type == battle.TypeIntermission {
			if c.autoReturn {
				c.send(`{"type":"run.return","seq":9999,"data":{}}`)
			}
			continue
		}
		return m
	}
}

func (c *client) snapshot() battle.Snapshot {
	c.t.Helper()
	m := c.receive()
	var s battle.Snapshot
	if m.Type != battle.TypeSnapshot {
		c.t.Fatalf("收到 %s %s，want snapshot", m.Type, m.Data)
	}
	if err := json.Unmarshal(m.Data, &s); err != nil {
		c.t.Fatal(err)
	}
	return s
}

// wantError 確認下一則回應是指定的錯誤。戰鬥同時在進行，先到的戰鬥訊息保留給之後讀取。
func (c *client) wantError(seq int64, code string) {
	c.t.Helper()
	var early []message
	m := c.next()
	for m.Type == battle.TypeEvents || m.Type == battle.TypeIntermission {
		early = append(early, m)
		m = c.next()
	}
	c.held = append(early, c.held...)
	var e errorData
	if err := json.Unmarshal(m.Data, &e); err != nil {
		c.t.Fatal(err)
	}
	if m.Type != typeError || m.Seq != seq || e.Code != code || e.Message == "" {
		c.t.Fatalf("收到 %s seq %d %+v，want error seq %d %s", m.Type, m.Seq, e, seq, code)
	}
}

// wantClose 讀到連線關閉為止，確認關閉原因。
func (c *client) wantClose(status websocket.StatusCode) {
	c.t.Helper()
	for {
		if _, _, err := c.conn.Read(c.ctx); err != nil {
			if got := websocket.CloseStatus(err); got != status {
				c.t.Fatalf("關閉狀態 = %v（%v），want %v", got, err, status)
			}
			return
		}
	}
}

// untilEnd 讀到戰鬥結束，回傳累積的戰報行數。
func (c *client) untilEnd(lines int) (battle.Update, int) {
	c.t.Helper()
	for {
		m := c.receive()
		var u battle.Update
		if m.Type != battle.TypeEvents {
			c.t.Fatalf("收到 %s %s，want events", m.Type, m.Data)
		}
		if err := json.Unmarshal(m.Data, &u); err != nil {
			c.t.Fatal(err)
		}
		lines += len(u.Lines)
		if u.Ended {
			return u, lines
		}
	}
}

func TestBattleFlow(t *testing.T) {
	_, url := serve(t, fast)
	c := dial(t, url)

	c.send(`{"type":"battle.start","seq":1,"data":{}}`)
	first := c.snapshot()
	if first.Style != content.StyleMixed || first.Ended {
		t.Fatalf("初始狀態 = %+v", first)
	}
	_, lines := c.untilEnd(len(first.Lines))

	c.send(`{"type":"report.style","seq":2,"data":{"style":"brief"}}`)
	brief := c.snapshot()
	if brief.Style != content.StyleBrief || len(brief.Lines) != lines || !brief.Ended {
		t.Errorf("切換後 %q，%d 行，want %d 行", brief.Style, len(brief.Lines), lines)
	}

	// 分出勝負後可以再開一場。
	c.send(`{"type":"battle.start","seq":3,"data":{"style":"brief"}}`)
	next := c.snapshot()
	if next.Style != content.StyleBrief || next.Ended || next.Fighters[0].HP != next.Fighters[0].MaxHP {
		t.Errorf("新戰鬥 = %+v", next)
	}
	c.untilEnd(0)
}

func TestInvalidMessages(t *testing.T) {
	_, url := serve(t, slowTicks)
	c := dial(t, url)

	tests := []struct {
		name string
		send string
		seq  int64
		code string
	}{
		{"不是 JSON", `hello`, 0, codeBadMessage},
		{"不是物件", `[1]`, 0, codeBadMessage},
		{"null", `null`, 0, codeBadMessage},
		{"外層未知欄位", `{"type":"battle.start","seq":1,"tick":5}`, 0, codeBadMessage},
		{"多餘內容", `{"type":"battle.start","seq":1}{}`, 0, codeBadMessage},
		{"缺 type", `{"seq":1}`, 0, codeBadMessage},
		{"缺 seq", `{"type":"battle.start"}`, 0, codeBadMessage},
		{"seq 為負", `{"type":"battle.start","seq":-1}`, 0, codeBadMessage},
		{"seq 非整數", `{"type":"battle.start","seq":1.5}`, 0, codeBadMessage},
		{"未知類型", `{"type":"battle.attack","seq":2,"data":{}}`, 2, codeUnknownType},
		{"缺 data", `{"type":"battle.start","seq":3}`, 3, codeInvalidData},
		{"data 不是物件", `{"type":"battle.start","seq":4,"data":"rapier"}`, 4, codeInvalidData},
		{"夾帶判定欄位", `{"type":"battle.start","seq":5,"data":{"hp":9999}}`, 5, codeInvalidData},
		{"指定武器", `{"type":"battle.start","seq":6,"data":{"weapon":"rapier"}}`, 6, codeInvalidData},
		{"開戰時風格未知", `{"type":"battle.start","seq":7,"data":{"style":"x"}}`, 7, codeInvalidData},
		{"尚未開戰", `{"type":"report.style","seq":8,"data":{"style":"brief"}}`, 8, codeNoBattle},
		{"切換欄位錯誤", `{"type":"report.style","seq":9,"data":{"name":"brief"}}`, 9, codeInvalidData},
		{"切換風格未知", `{"type":"report.style","seq":10,"data":{"style":"x"}}`, 10, codeInvalidData},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c.t = t
			c.send(tt.send)
			c.wantError(tt.seq, tt.code)
		})
	}
	c.t = t

	// 錯誤不影響連線與進行中的戰鬥。
	c.send(`{"type":"battle.start","seq":20,"data":{}}`)
	c.snapshot()
	c.send(`{"type":"battle.start","seq":21,"data":{}}`)
	c.wantError(21, codeBattleInProgress)
	c.send(`oops`)
	c.wantError(0, codeBadMessage)
	c.send(`{"type":"report.style","seq":22,"data":{"style":"brief"}}`)
	if s := c.snapshot(); s.Style != content.StyleBrief || s.Ended {
		t.Errorf("戰鬥狀態 = %+v", s)
	}
}

func TestProtocolViolations(t *testing.T) {
	tests := []struct {
		name   string
		kind   websocket.MessageType
		data   string
		status websocket.StatusCode
	}{
		{"二進位訊息", websocket.MessageBinary, `{}`, websocket.StatusUnsupportedData},
		{"訊息過大", websocket.MessageText, strings.Repeat("a", 4097), websocket.StatusMessageTooBig},
	}
	_, url := serve(t, slowTicks)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := dial(t, url)
			if err := c.conn.Write(c.ctx, tt.kind, []byte(tt.data)); err != nil {
				t.Fatal(err)
			}
			c.wantClose(tt.status)
		})
	}
}

func TestRateLimit(t *testing.T) {
	// 補充速度趨近於零，測試結果不受執行速度影響。
	_, url := serve(t, Options{Rate: 1e-9, Burst: 2, MaxDropped: 3})
	c := dial(t, url)
	for _, seq := range []string{"1", "2"} {
		c.send(`{"type":"nope","seq":` + seq + `}`)
	}
	c.wantError(1, codeUnknownType)
	c.wantError(2, codeUnknownType)
	c.send(`{"type":"battle.start","seq":3,"data":{}}`)
	c.wantError(3, codeRateLimited)
	c.send(`junk`)
	c.wantError(0, codeRateLimited)
	c.send(`junk`)
	c.wantClose(websocket.StatusPolicyViolation)
}

func TestCrossOriginRejected(t *testing.T) {
	_, url := serve(t, slowTicks)
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": {"https://evil.example"}, "Cookie": {account.CookieName + "=" + newToken()}},
	})
	if err == nil {
		_ = conn.CloseNow()
		t.Fatal("跨來源連線應被拒絕")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("回應 = %+v", resp)
	}
}

func TestClose(t *testing.T) {
	g, url := serve(t, fast)
	idle := dial(t, url)
	fighting := dial(t, url)
	fighting.send(`{"type":"battle.start","seq":1,"data":{}}`)
	fighting.snapshot()

	closed := make(chan struct{})
	// 客戶端要持續讀取才能回應關閉交握。
	done := make(chan error, 2)
	for _, c := range []*client{idle, fighting} {
		go func() {
			for {
				if _, _, err := c.conn.Read(c.ctx); err != nil {
					done <- err
					return
				}
			}
		}()
	}
	go func() {
		g.Close()
		close(closed)
	}()

	for range 2 {
		if err := <-done; websocket.CloseStatus(err) != websocket.StatusGoingAway {
			t.Errorf("關閉原因 = %v", err)
		}
	}
	select {
	case <-closed:
	case <-time.After(waitLimit):
		t.Fatal("Close 沒有返回")
	}

	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, url, withToken(newToken()))
	if err == nil {
		_ = conn.CloseNow()
		t.Fatal("關閉後應拒絕新連線")
	}
	if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("回應 = %+v", resp)
	}
}

func TestKeepAliveDisconnectsDeadClient(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	g := New(c, newFakeAuth(), newFakeCharacters(c), Options{PingInterval: 10 * time.Millisecond, WriteTimeout: 50 * time.Millisecond})
	defer g.Close()
	ended := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.ServeHTTP(w, r)
		close(ended)
	}))
	defer srv.Close()

	dial(t, srv.URL) // 不讀取的客戶端不會回應 ping
	select {
	case <-ended:
	case <-time.After(waitLimit):
		t.Fatal("沒有中斷無回應的連線")
	}
}

func TestBucket(t *testing.T) {
	start := time.Unix(0, 0)
	b := newBucket(2, 3, start)
	steps := []struct {
		after time.Duration
		want  bool
	}{
		{0, true}, {0, true}, {0, true}, {0, false},
		{499 * time.Millisecond, false},
		{500 * time.Millisecond, true}, {500 * time.Millisecond, false},
		{time.Hour, true}, {time.Hour, true}, {time.Hour, true}, {time.Hour, false},
		{time.Minute, false}, // 時間倒退不補充
	}
	for i, s := range steps {
		if got := b.allow(start.Add(s.after)); got != s.want {
			t.Errorf("第 %d 步（%v）= %v", i, s.after, got)
		}
	}
}

func TestDecodeStrict(t *testing.T) {
	var v reportStyle
	if err := decodeStrict([]byte(` {"style":"brief"} `), &v); err != nil || v.Style != "brief" {
		t.Errorf("v = %+v，err = %v", v, err)
	}
	if err := decodeStrict(nil, &v); err == nil || errors.Is(err, context.Canceled) {
		t.Errorf("空內容 = %v", err)
	}
}
