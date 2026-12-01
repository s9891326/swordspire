// Package gateway 處理 WebSocket 連線：驗證與限制客戶端訊息，把意圖交給戰鬥房間。
//
// 客戶端只送意圖，判定與亂數都在伺服器。
package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math/rand/v2"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/party"
)

// 伺服器主動中斷連線時使用的應用程式關閉碼，客戶端據此顯示原因。
const (
	// StatusReplaced 表示同一帳號有了新連線。
	StatusReplaced websocket.StatusCode = 4001
	// StatusLoggedOut 表示這次登入已登出。
	StatusLoggedOut websocket.StatusCode = 4002
)

var (
	errReplaced  = errors.New("已在其他地方連線")
	errLoggedOut = errors.New("已登出")
)

// Authenticator 驗證 session token；無效時回傳 account.ErrUnauthorized。
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (account.Identity, error)
}

// Characters 讀取與結算角色。
type Characters interface {
	Get(ctx context.Context, accountID int64) (account.Sheet, error)
	Settle(ctx context.Context, accountID int64, g account.Gain) (account.Progress, error)
}

// Options 是閘道的連線限制，零值欄位使用預設值。
type Options struct {
	ReadLimit    int64         // 單則訊息的位元組上限
	Rate         float64       // 每秒可收的訊息數
	Burst        int           // 瞬間可收的訊息數
	MaxDropped   int           // 超量丟棄的訊息累積到此數就中斷連線
	WriteTimeout time.Duration // 單次寫入與保活回應的時限
	PingInterval time.Duration
	TickInterval time.Duration // 戰鬥 tick 的間隔
}

func (o Options) withDefaults() Options {
	defaults := Options{
		ReadLimit: 4096, Rate: 5, Burst: 10, MaxDropped: 50,
		WriteTimeout: 10 * time.Second, PingInterval: 30 * time.Second,
		TickInterval: battle.TickInterval,
	}
	if o.ReadLimit > 0 {
		defaults.ReadLimit = o.ReadLimit
	}
	if o.Rate > 0 {
		defaults.Rate = o.Rate
	}
	if o.Burst > 0 {
		defaults.Burst = o.Burst
	}
	if o.MaxDropped > 0 {
		defaults.MaxDropped = o.MaxDropped
	}
	if o.WriteTimeout > 0 {
		defaults.WriteTimeout = o.WriteTimeout
	}
	if o.PingInterval > 0 {
		defaults.PingInterval = o.PingInterval
	}
	if o.TickInterval > 0 {
		defaults.TickInterval = o.TickInterval
	}
	return defaults
}

// Gateway 是 WebSocket 端點。
type Gateway struct {
	content    *content.Content
	auth       Authenticator
	characters Characters
	opts       Options
	parties    *party.Service

	ctx    context.Context // Close 時取消
	cancel context.CancelFunc

	mu     sync.Mutex // 保護 closed、online 與 conns.Add 的先後
	closed bool
	online map[int64]*connection // 每個帳號唯一有效的連線
	conns  sync.WaitGroup
}

// connection 是一個帳號的有效連線。
type connection struct {
	sessionID string
	kick      context.CancelCauseFunc // 以指定原因中斷連線
}

// New 建立閘道。
func New(c *content.Content, auth Authenticator, characters Characters, opts Options) *Gateway {
	ctx, cancel := context.WithCancel(context.Background())
	return &Gateway{
		content: c, auth: auth, characters: characters, opts: opts.withDefaults(), ctx: ctx, cancel: cancel,
		parties: party.NewService(nil),
		online:  make(map[int64]*connection),
	}
}

// Disconnect 中斷用指定登入建立的連線，在登出時呼叫。
func (g *Gateway) Disconnect(sessionID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, c := range g.online {
		if c.sessionID == sessionID {
			c.kick(errLoggedOut)
		}
	}
}

// register 讓 c 成為帳號的有效連線，並中斷原本的連線。回傳這條連線的組隊身分。
func (g *Gateway) register(accountID int64, c *connection) *party.Client {
	g.mu.Lock()
	defer g.mu.Unlock()
	if old := g.online[accountID]; old != nil {
		old.kick(errReplaced)
	}
	g.online[accountID] = c
	// 與連線的取代順序一致：最後登記的連線持有組隊身分。
	return g.parties.Connect(accountID)
}

// unregister 移除 c；已被新連線取代時不動新連線。
func (g *Gateway) unregister(accountID int64, c *connection) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.online[accountID] == c {
		delete(g.online, accountID)
	}
}

// Close 中斷所有連線並等待它們的戰鬥房間結束，之後拒絕新連線。
// http.Server.Shutdown 不處理 WebSocket 連線，關閉伺服器時需另外呼叫。
func (g *Gateway) Close() {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	g.cancel()
	g.conns.Wait()
}

// ServeHTTP 接受已登入的 WebSocket 連線並服務到它中斷為止。跨來源的瀏覽器連線會被拒絕。
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		http.Error(w, "伺服器關閉中", http.StatusServiceUnavailable)
		return
	}
	g.conns.Add(1)
	g.mu.Unlock()
	defer g.conns.Done()

	token := account.Token(r)
	identity, err := g.auth.Authenticate(r.Context(), token)
	if errors.Is(err, account.ErrUnauthorized) {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	if err != nil {
		slog.Error("驗證 WebSocket 連線失敗", "error", err)
		http.Error(w, "伺服器發生錯誤", http.StatusInternalServerError)
		return
	}

	ws, err := websocket.Accept(w, r, nil)
	if err != nil { // Accept 已寫出錯誤回應
		slog.Debug("拒絕 WebSocket 連線", "error", err)
		return
	}
	ws.SetReadLimit(g.opts.ReadLimit)

	ctx, cancel := context.WithCancel(r.Context())
	s := &session{gateway: g, ws: ws, accountID: identity.Account.ID}
	// 關閉閘道、被新連線取代或登出時，送出關閉原因並讓讀取返回。
	kicked, kick := context.WithCancelCause(g.ctx)
	closed := make(chan struct{})
	stop := context.AfterFunc(kicked, func() {
		defer close(closed)
		status, reason := closeReason(context.Cause(kicked))
		_ = ws.Close(status, reason)
	})

	conn := &connection{sessionID: identity.SessionID, kick: kick}
	s.party = g.register(identity.Account.ID, conn)
	defer g.unregister(identity.Account.ID, conn)
	// 登記後再驗證一次：兩次驗證之間登出時，Disconnect 可能還看不到這條連線。
	if _, err := g.auth.Authenticate(ctx, token); errors.Is(err, account.ErrUnauthorized) {
		kick(errLoggedOut)
	}

	s.wg.Go(func() { s.keepAlive(ctx) })
	s.wg.Go(func() { s.forwardParty(ctx) })
	err = s.read(ctx)
	slog.Debug("WebSocket 連線結束", "account", identity.Account.ID, "error", err)

	if !stop() {
		<-closed
	}
	cancel()
	kick(nil) // 釋放 context
	// 連線多半已中斷，這裡只確保資源釋放。
	_ = ws.CloseNow()
	// 離開隊伍；ctx 已取消，轉送 goroutine 不會把 channel 關閉當成過慢。
	g.parties.Disconnect(s.party)
	s.wg.Wait()
}

func closeReason(cause error) (websocket.StatusCode, string) {
	switch {
	case errors.Is(cause, errReplaced):
		return StatusReplaced, errReplaced.Error()
	case errors.Is(cause, errLoggedOut):
		return StatusLoggedOut, errLoggedOut.Error()
	default:
		return websocket.StatusGoingAway, "伺服器關閉"
	}
}

// session 是一條連線。room 與 sub 只由讀取 goroutine 使用。
type session struct {
	gateway   *Gateway
	ws        *websocket.Conn
	accountID int64
	party     *party.Client
	wg        sync.WaitGroup // 這條連線啟動的 goroutine

	room *battle.Room
	sub  *battle.Subscriber
	stop context.CancelFunc // 結束目前的房間
	// forwarded 在目前房間的訊息轉送結束時關閉。
	forwarded chan struct{}
	// leaving 在主動離開房間前關閉，用來區分被房間移除。
	leaving chan struct{}
}

// read 逐則處理客戶端訊息，直到連線中斷或違規。
func (s *session) read(ctx context.Context) error {
	opts := s.gateway.opts
	limit := newBucket(opts.Rate, opts.Burst, time.Now())
	dropped := 0
	for {
		kind, data, err := s.ws.Read(ctx)
		if err != nil {
			return fmt.Errorf("讀取: %w", err)
		}
		if kind != websocket.MessageText {
			return s.ws.Close(websocket.StatusUnsupportedData, "只接受文字訊息")
		}
		allowed := limit.allow(time.Now())
		if !allowed {
			if dropped++; dropped >= opts.MaxDropped {
				return s.ws.Close(websocket.StatusPolicyViolation, "訊息過於頻繁")
			}
		}

		var req request
		if err := decodeStrict(data, &req); err != nil || req.Type == "" || req.Seq < 1 {
			code, message := codeBadMessage, "訊息必須是含 type 與正整數 seq 的 JSON 物件"
			if !allowed {
				code, message = codeRateLimited, "訊息過於頻繁"
			}
			if err := s.fail(ctx, 0, code, message); err != nil {
				return err
			}
			continue
		}
		if !allowed {
			if err := s.fail(ctx, req.Seq, codeRateLimited, "訊息過於頻繁"); err != nil {
				return err
			}
			continue
		}
		if err := s.handle(ctx, req); err != nil {
			return err
		}
	}
}

// handle 執行一則格式正確的訊息；回傳錯誤代表連線應中斷。
func (s *session) handle(ctx context.Context, req request) error {
	switch req.Type {
	case typeBattleStart:
		return s.startBattle(ctx, req)
	case typeReportStyle:
		return s.setStyle(ctx, req)
	case typePartyCreate, typePartyJoin, typePartyLeave, typePartyReady, typePartyKick,
		typePartyTransfer, typePartyFloor, typePartyDepart, typePartyList:
		return s.handleParty(ctx, req)
	default:
		return s.fail(ctx, req.Seq, codeUnknownType, "未知的訊息種類")
	}
}

func (s *session) startBattle(ctx context.Context, req request) error {
	var data battleStart
	if err := decodeStrict(req.Data, &data); err != nil {
		return s.fail(ctx, req.Seq, codeInvalidData, "battle.start 只接受 style")
	}
	if data.Style == "" {
		data.Style = content.StyleMixed
	}
	if _, ok := s.gateway.content.Styles[data.Style]; !ok {
		return s.fail(ctx, req.Seq, codeInvalidData, "未知的戰報風格")
	}
	if s.room != nil {
		select {
		case <-s.room.Over():
		default:
			return s.fail(ctx, req.Seq, codeBattleInProgress, "戰鬥進行中")
		}
	}

	sheet, err := s.gateway.characters.Get(ctx, s.accountID)
	if errors.Is(err, account.ErrNoCharacter) {
		return s.fail(ctx, req.Seq, codeNoCharacter, account.ErrNoCharacter.Error())
	}
	if err != nil {
		slog.Error("讀取角色失敗", "account", s.accountID, "error", err)
		return s.fail(ctx, req.Seq, codeInternal, "無法開始戰鬥")
	}

	seed1, seed2 := rand.Uint64(), rand.Uint64()
	hero := battle.Hero{
		Name: sheet.Name, WeaponID: sheet.WeaponID, SkillIDs: sheet.SkillIDs,
		HP: sheet.Stats.HP, SP: sheet.Stats.SP, Attack: sheet.Stats.Attack, Defense: sheet.Stats.Defense,
		Strength: sheet.Stats.Strength, Agility: sheet.Stats.Agility,
	}
	rng := rand.New(rand.NewPCG(seed1, seed2))
	room, err := battle.New(s.gateway.content, hero, rng, s.gateway.settle(s.accountID, sheet.WeaponID))
	if err != nil {
		slog.Error("建立戰鬥失敗", "error", err)
		return s.fail(ctx, req.Seq, codeInternal, "無法開始戰鬥")
	}
	s.leaveRoom(ctx)

	roomCtx, stop := context.WithCancel(ctx)
	interval := s.gateway.opts.TickInterval
	s.wg.Go(func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		room.Run(roomCtx, ticker.C)
	})
	sub, err := room.Join(ctx, data.Style)
	if err != nil {
		stop()
		return fmt.Errorf("加入戰鬥房間: %w", err)
	}
	// 記下種子以便重現戰鬥。
	slog.Info("開始戰鬥", "account", s.accountID, "hero", hero, "seed1", seed1, "seed2", seed2)

	s.room, s.sub, s.stop = room, sub, stop
	s.forwarded, s.leaving = make(chan struct{}), make(chan struct{})
	forwarded, leaving := s.forwarded, s.leaving
	s.wg.Go(func() {
		defer close(forwarded)
		s.forward(ctx, sub, leaving)
	})
	return nil
}

// settle 把戰鬥結果存進帳號的角色。
func (g *Gateway) settle(accountID int64, weaponID string) battle.Settle {
	return func(ctx context.Context, r battle.Result) (battle.Settlement, error) {
		gain := account.Gain{
			WeaponID: weaponID, Proficiency: r.Hits,
			Exp: r.Reward.Exp, Coins: r.Reward.Coins, Items: r.Reward.Items,
		}
		p, err := g.characters.Settle(ctx, accountID, gain)
		if err != nil {
			return battle.Settlement{}, err
		}
		out := battle.Settlement{
			Exp: gain.Exp, Coins: gain.Coins, Proficiency: gain.Proficiency,
			Level: p.Level, LevelsGained: p.LevelsGained, PointsGained: p.PointsGained,
			Items: []battle.ItemGain{}, Unlocked: []string{},
		}
		for _, id := range slices.Sorted(maps.Keys(gain.Items)) {
			out.Items = append(out.Items, battle.ItemGain{Name: g.content.Items[id].Name, Quantity: gain.Items[id]})
		}
		for _, id := range p.Unlocked {
			out.Unlocked = append(out.Unlocked, g.content.Skills[id].Name)
		}
		return out, nil
	}
}

func (s *session) setStyle(ctx context.Context, req request) error {
	var data reportStyle
	if err := decodeStrict(req.Data, &data); err != nil {
		return s.fail(ctx, req.Seq, codeInvalidData, "report.style 只接受 style")
	}
	if _, ok := s.gateway.content.Styles[data.Style]; !ok {
		return s.fail(ctx, req.Seq, codeInvalidData, "未知的戰報風格")
	}
	if s.room == nil {
		return s.fail(ctx, req.Seq, codeNoBattle, "尚未開始戰鬥")
	}
	if err := s.room.SetStyle(ctx, s.sub, data.Style); err != nil {
		return fmt.Errorf("切換戰報風格: %w", err)
	}
	return nil
}

// leaveRoom 結束目前的房間，並等它的訊息轉送完畢，避免新舊戰鬥的訊息交錯。
func (s *session) leaveRoom(ctx context.Context) {
	if s.room == nil {
		return
	}
	close(s.leaving)
	// 房間可能已經關閉，錯誤無需處理。
	_ = s.room.Leave(ctx, s.sub)
	<-s.forwarded
	s.stop()
	s.room, s.sub = nil, nil
}

// forward 把房間訊息寫給客戶端。寫入失敗或被房間移除時中斷連線。
func (s *session) forward(ctx context.Context, sub *battle.Subscriber, leaving <-chan struct{}) {
	for m := range sub.Messages() {
		if err := s.write(ctx, response{Type: m.Type, Data: m.Data}); err != nil {
			slog.Debug("寫入失敗", "error", err)
			_ = s.ws.CloseNow()
			return
		}
	}
	select {
	case <-leaving:
	case <-ctx.Done():
	default:
		_ = s.ws.Close(websocket.StatusPolicyViolation, "接收速度過慢")
	}
}

func (s *session) fail(ctx context.Context, seq int64, code, message string) error {
	return s.write(ctx, response{Type: typeError, Seq: seq, Data: errorData{Code: code, Message: message}})
}

// write 可由多個 goroutine 同時呼叫。
func (s *session) write(ctx context.Context, m response) error {
	ctx, cancel := context.WithTimeout(ctx, s.gateway.opts.WriteTimeout)
	defer cancel()
	if err := wsjson.Write(ctx, s.ws, m); err != nil {
		return fmt.Errorf("寫入 %s: %w", m.Type, err)
	}
	return nil
}

// keepAlive 定期 ping，沒有回應就中斷連線。
func (s *session) keepAlive(ctx context.Context) {
	ticker := time.NewTicker(s.gateway.opts.PingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		pingCtx, cancel := context.WithTimeout(ctx, s.gateway.opts.WriteTimeout)
		err := s.ws.Ping(pingCtx)
		cancel()
		if err != nil {
			_ = s.ws.CloseNow()
			return
		}
	}
}
