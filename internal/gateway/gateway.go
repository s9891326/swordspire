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
	// Equip 把背包裡的裝備換到指定的裝備欄（整備點換裝，WLD-15）。
	Equip(ctx context.Context, accountID, equipmentID int64, slot account.Slot) (account.Sheet, error)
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
	// Live 為 true 時戰鬥依 tick 逐步進行；預設每一關立即打完，只送出結果。
	Live bool
	// Friends 供好友組隊邀請查詢關係，nil 時不接受 friend.invite。
	Friends Friends
	// Metrics 接收連線與戰鬥房間的指標，nil 時不收集。
	Metrics Recorder
	// Now 是判斷限時活動期間的時鐘，nil 時使用 time.Now。
	Now func() time.Time
}

// Recorder 接收閘道的指標，需可由多個 goroutine 同時呼叫。
type Recorder interface {
	battle.Observer
	RoomStarted()
	RoomEnded()
	ConnOpened()
	ConnClosed()
}

type noMetrics struct{}

func (noMetrics) ObserveTick(time.Duration) {}
func (noMetrics) RoomStarted()              {}
func (noMetrics) RoomEnded()                {}
func (noMetrics) ConnOpened()               {}
func (noMetrics) ConnClosed()               {}

// flushTimeout 是關閉時等待戰鬥的最後訊息送達客戶端的時限。
const flushTimeout = 2 * time.Second

func (o Options) withDefaults() Options {
	defaults := Options{
		ReadLimit: 4096, Rate: 5, Burst: 10, MaxDropped: 50,
		WriteTimeout: 10 * time.Second, PingInterval: 30 * time.Second,
		TickInterval: battle.TickInterval, Live: o.Live, Metrics: o.Metrics, Friends: o.Friends, Now: o.Now,
	}
	if defaults.Now == nil {
		defaults.Now = time.Now
	}
	if defaults.Metrics == nil {
		defaults.Metrics = noMetrics{}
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

	ctx    context.Context // Close 中斷連線時取消
	cancel context.CancelFunc
	// drain 在 Close 開始時取消，讓戰鬥房間先中止並結算，之後才中斷連線。
	drain      context.Context
	startDrain context.CancelFunc
	rooms      sync.WaitGroup // Close 開始前啟動的戰鬥房間

	mu     sync.Mutex // 保護 closed、online 與 conns.Add、rooms.Add 的先後
	closed bool
	online map[int64]*connection // 每個帳號唯一有效的連線
	trips  map[int64]trip        // 帳號最近一場仍存在的戰鬥，由 mu 保護
	// refills 是帳號的自動補給門檻，由客戶端在連線與變更時送來，由 mu 保護。
	refills map[int64]int
	// conns 計算進行中的連線與戰鬥房間；房間只由進行中的連線建立。
	conns sync.WaitGroup
}

// trip 是帳號參加的戰鬥，新連線據此接回。
type trip struct {
	room   *battle.Room
	player string // 帳號的角色 ID
}

// connection 是一個帳號的有效連線。
type connection struct {
	sessionID string
	kick      context.CancelCauseFunc // 以指定原因中斷連線
	session   *session
}

// New 建立閘道。
func New(c *content.Content, auth Authenticator, characters Characters, opts Options) *Gateway {
	ctx, cancel := context.WithCancel(context.Background())
	drain, startDrain := context.WithCancel(context.Background())
	g := &Gateway{
		content: c, auth: auth, characters: characters, opts: opts.withDefaults(), ctx: ctx, cancel: cancel,
		drain: drain, startDrain: startDrain,
		parties: party.NewService(nil),
		online:  make(map[int64]*connection),
		trips:   make(map[int64]trip),
		refills: make(map[int64]int),
	}
	g.parties.OfferEvent(g.eventOpen)
	return g
}

// eventOpen 回報限時活動魔王現在是否開放挑戰（MON-07）。
func (g *Gateway) eventOpen() bool { return g.content.Rules.EventBoss.Open(g.opts.Now()) }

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

// register 讓 c 成為帳號的有效連線並取得組隊身分，同時中斷原本的連線。
// 回傳帳號可能可以接回的戰鬥。
func (g *Gateway) register(accountID int64, c *connection) (trip, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if old := g.online[accountID]; old != nil {
		old.kick(errReplaced)
	}
	// 與連線的取代順序一致：最後登記的連線持有組隊身分。
	// 組隊身分在放進 online 前設定，之後不再更改。
	c.session.party = g.parties.Connect(accountID)
	g.online[accountID] = c
	t, ok := g.trips[accountID]
	return t, ok
}

// startTrip 記錄 accounts 依序以第 i 位角色進入 room，回傳各帳號目前的連線 (離線為 nil)。
// 之後建立的連線由 register 取得這場戰鬥。需在房間啟動前呼叫。
func (g *Gateway) startTrip(room *battle.Room, accounts []int64) []*session {
	g.mu.Lock()
	defer g.mu.Unlock()
	sessions := make([]*session, len(accounts))
	for i, id := range accounts {
		g.trips[id] = trip{room: room, player: battle.PlayerID(i)}
		if c := g.online[id]; c != nil {
			sessions[i] = c.session
		}
	}
	return sessions
}

// endTrips 清除已結束的房間。
func (g *Gateway) endTrips(room *battle.Room) {
	g.mu.Lock()
	defer g.mu.Unlock()
	maps.DeleteFunc(g.trips, func(_ int64, t trip) bool { return t.room == room })
}

// unregister 移除 c；已被新連線取代時不動新連線。
func (g *Gateway) unregister(accountID int64, c *connection) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.online[accountID] == c {
		delete(g.online, accountID)
	}
}

// Close 安全關閉閘道：拒絕新連線，中止進行中的爬塔並結算（NFR-10），
// 把最後的戰鬥訊息送給客戶端，再中斷所有連線。
// http.Server.Shutdown 不處理 WebSocket 連線，關閉伺服器時需另外呼叫。
func (g *Gateway) Close() {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	g.startDrain()
	g.rooms.Wait()
	g.flush()
	g.cancel()
	g.conns.Wait()
}

// flush 等各連線送完已結束房間的訊息，最多等 flushTimeout。
func (g *Gateway) flush() {
	g.mu.Lock()
	var sessions []*session
	for _, c := range g.online {
		sessions = append(sessions, c.session)
	}
	g.mu.Unlock()
	timeout := time.After(flushTimeout)
	for _, s := range sessions {
		w := s.current()
		if w == nil {
			continue
		}
		select {
		case <-w.forwarded:
		case <-timeout:
			return
		}
	}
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
	g.opts.Metrics.ConnOpened()
	defer g.opts.Metrics.ConnClosed()

	ctx, cancel := context.WithCancel(r.Context())
	s := &session{gateway: g, ws: ws, accountID: identity.Account.ID, style: content.StyleMixed}
	// 關閉閘道、被新連線取代或登出時，送出關閉原因並讓讀取返回。
	kicked, kick := context.WithCancelCause(g.ctx)
	closed := make(chan struct{})
	stop := context.AfterFunc(kicked, func() {
		defer close(closed)
		status, reason := closeReason(context.Cause(kicked))
		_ = ws.Close(status, reason)
	})

	conn := &connection{sessionID: identity.SessionID, kick: kick, session: s}
	s.ctx = ctx
	previous, resumable := g.register(identity.Account.ID, conn)
	defer g.unregister(identity.Account.ID, conn)
	// 登記後再驗證一次：兩次驗證之間登出時，Disconnect 可能還看不到這條連線。
	if _, err := g.auth.Authenticate(ctx, token); errors.Is(err, account.ErrUnauthorized) {
		kick(errLoggedOut)
	}

	s.wg.Go(func() { s.keepAlive(ctx) })
	s.wg.Go(func() { s.forwardParty(ctx) })
	if resumable {
		s.resume(previous)
	}
	err = s.read(ctx)
	slog.Debug("WebSocket 連線結束", "account", identity.Account.ID, "error", err)

	if !stop() {
		<-closed
	}
	cancel()
	loggedOut := errors.Is(context.Cause(kicked), errLoggedOut)
	kick(nil) // 釋放 context
	// 連線多半已中斷，這裡只確保資源釋放。
	_ = ws.CloseNow()
	// ctx 已取消，轉送 goroutine 不會把 channel 關閉當成過慢。
	// 登出視為離開隊伍；其他中斷在戰鬥中保留位置。
	if loggedOut {
		g.parties.Quit(s.party)
	} else {
		g.parties.Disconnect(s.party)
	}
	// 房間沒有保留這個角色時，隊伍位置也不保留。
	if !s.close() {
		g.parties.Expire(s.accountID)
	}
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

// session 是一條連線。
type session struct {
	gateway   *Gateway
	ws        *websocket.Conn
	ctx       context.Context // 連線中斷時取消；建立後不再更改
	accountID int64
	party     *party.Client
	wg        sync.WaitGroup // 這條連線啟動的 goroutine

	// mu 保護以下欄位：隊長出發時，其他成員的連線由隊長的讀取 goroutine 加入房間。
	mu       sync.Mutex
	closed   bool   // 連線正在結束，不再加入房間
	style    string // 偏好的戰報風格
	watching *watching
}

// watching 是一條連線正在觀看的戰鬥房間。
type watching struct {
	room *battle.Room
	sub  *battle.Subscriber
	// forwarded 在房間訊息轉送結束時關閉。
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
	case typeRunRefill:
		return s.setRefill(ctx, req)
	case typeRunMode, typeRunPotion, typeRunEquip, typeRunContinue, typeRunReturn, typeRunAdvance:
		return s.handleRun(ctx, req)
	case typePartyCreate, typePartyJoin, typePartyLeave, typePartyMode, typePartyKick,
		typePartyTransfer, typePartyFloor, typePartyDepart, typePartyList, typeChatSend:
		return s.handleParty(ctx, req)
	case typeFriendInvite:
		return s.inviteFriend(ctx, req)
	default:
		return s.fail(ctx, req.Seq, codeUnknownType, "未知的訊息種類")
	}
}

func (s *session) startBattle(ctx context.Context, req request) error {
	var data battleStart
	if err := decodeStrict(req.Data, &data); err != nil {
		return s.fail(ctx, req.Seq, codeInvalidData, "battle.start 只接受 style 與 event")
	}
	if data.Style == "" {
		data.Style = content.StyleMixed
	}
	if _, ok := s.gateway.content.Styles[data.Style]; !ok {
		return s.fail(ctx, req.Seq, codeInvalidData, "未知的戰報風格")
	}
	if s.fighting() {
		return s.fail(ctx, req.Seq, codeBattleInProgress, "戰鬥進行中")
	}
	if s.gateway.parties.Joined(s.party) {
		return s.fail(ctx, req.Seq, codeInParty, "組隊中，請由隊長出發")
	}
	floor := 1
	if data.Event {
		if !s.gateway.eventOpen() {
			return s.fail(ctx, req.Seq, codeEventClosed, party.ErrEventClosed.Error())
		}
		floor = content.EventFloor
	}

	sheet, err := s.gateway.characters.Get(ctx, s.accountID)
	if errors.Is(err, account.ErrNoCharacter) {
		return s.fail(ctx, req.Seq, codeNoCharacter, account.ErrNoCharacter.Error())
	}
	if err != nil {
		slog.Error("讀取角色失敗", "account", s.accountID, "error", err)
		return s.fail(ctx, req.Seq, codeInternal, "無法開始戰鬥")
	}

	if data.Floor != 0 && !data.Event {
		if !slices.Contains(s.gateway.content.Rules.Tower.StartStages(sheet.UnlockedStages), data.Floor) {
			return s.fail(ctx, req.Seq, codeFloorLocked, "這個起始關尚未解鎖")
		}
		floor = data.Floor
	}

	hero := s.gateway.hero(s.accountID, sheet)
	room, seeds, err := s.gateway.newRoom([]battle.Hero{hero}, floor)
	if err != nil {
		slog.Error("建立戰鬥失敗", "error", err)
		return s.fail(ctx, req.Seq, codeInternal, "無法開始戰鬥")
	}
	// 讀取角色期間換了新連線時，由新連線觀看。
	if current := s.gateway.startTrip(room, []int64{s.accountID})[0]; current != nil {
		current.watch(room, battle.PlayerID(0), data.Style)
	}
	// 記下種子以便重現戰鬥。
	slog.Info("開始戰鬥", "account", s.accountID, "heroes", loggable([]battle.Hero{hero}), "seed1", seeds[0], "seed2", seeds[1])
	s.gateway.run(room, nil)
	return nil
}

// hero 是帳號角色進場時的設定。
func (g *Gateway) hero(accountID int64, sheet account.Sheet) battle.Hero {
	return battle.Hero{
		Name: sheet.Name, WeaponID: g.heroWeaponID(sheet), SkillIDs: sheet.SkillIDs,
		HP: sheet.Stats.HP, SP: sheet.Stats.SP, Attack: sheet.Stats.Attack, Defense: sheet.Stats.Defense,
		Strength: sheet.Stats.Strength, Agility: sheet.Stats.Agility, Effects: sheet.Stats.Effects,
		Spirit: sheet.Stats.Spirit, Luck: sheet.Stats.Luck,
		Layers:  g.content.Rules.Tower.OpenLayers(sheet.UnlockedStages),
		Items:   maps.Clone(sheet.Items),
		Settle:  g.settle(accountID),
		Refill:  g.refill(accountID),
		Abandon: func() { g.parties.Expire(accountID) },
		OffHand: offHandName(g.content, sheet),
		Spares:  g.spares(sheet),
		Weapon:  g.heroWeapon(sheet),
		Equip:   g.equip(accountID),
	}
}

// loggable 回傳去掉結算函式的副本，供日誌記錄。
func loggable(heroes []battle.Hero) []battle.Hero {
	out := slices.Clone(heroes)
	for i := range out {
		out[i].Settle, out[i].Abandon, out[i].Equip = nil, nil, nil
	}
	return out
}

// newRoom 以新的隨機種子建立戰鬥房間。
func (g *Gateway) newRoom(heroes []battle.Hero, floor int) (*battle.Room, [2]uint64, error) {
	seeds := [2]uint64{rand.Uint64(), rand.Uint64()}
	start := battle.WithFloor(floor)
	if floor == content.EventFloor {
		start = battle.WithEventBoss()
	}
	room, err := battle.New(g.content, heroes, rand.New(rand.NewPCG(seeds[0], seeds[1])),
		start, battle.WithObserver(g.opts.Metrics), g.instant())
	return room, seeds, err
}

// run 啟動房間；成員需先用 watch 訂閱。finished 非 nil 時在分出勝負或房間結束後呼叫一次。
// 只能由進行中的連線呼叫。閘道關閉中時房間會立即中止並結算。
func (g *Gateway) run(room *battle.Room, finished func()) {
	g.mu.Lock()
	tracked := !g.closed
	if tracked {
		g.rooms.Add(1)
	}
	g.mu.Unlock()
	g.opts.Metrics.RoomStarted()
	g.conns.Go(func() {
		if tracked {
			defer g.rooms.Done()
		}
		defer g.opts.Metrics.RoomEnded()
		ticker := time.NewTicker(g.opts.TickInterval)
		defer ticker.Stop()
		room.Run(g.drain, ticker.C)
		g.endTrips(room)
	})
	if finished == nil {
		return
	}
	g.conns.Go(func() {
		select {
		case <-room.Over():
		case <-room.Done():
		}
		finished()
	})
}

// watch 讓連線改看尚未啟動的 room；style 為空時用偏好的風格。連線正在結束時不加入。
func (s *session) watch(room *battle.Room, player, style string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if style != "" {
		s.style = style
	}
	var previous <-chan struct{}
	if old := s.watching; old != nil {
		close(old.leaving)
		// 房間可能已經關閉，錯誤無需處理。
		_, _ = old.room.Leave(s.ctx, old.sub)
		previous = old.forwarded
	}
	s.attach(room, room.Subscribe(player, s.style), previous)
}

// resume 讓新連線接回斷線前的戰鬥；無法接回時維持在大廳。
func (s *session) resume(t trip) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.watching != nil { // 已加入剛出發的戰鬥
		return
	}
	sub, err := t.room.Join(s.ctx, t.player, s.style)
	if err != nil {
		slog.Debug("沒有接回戰鬥", "account", s.accountID, "error", err)
		return
	}
	s.attach(t.room, sub, nil)
}

// attach 開始轉送 sub 的訊息；previous 非 nil 時先等它關閉。需持有 s.mu。
func (s *session) attach(room *battle.Room, sub *battle.Subscriber, previous <-chan struct{}) {
	w := &watching{room: room, sub: sub, forwarded: make(chan struct{}), leaving: make(chan struct{})}
	s.watching = w
	s.wg.Go(func() {
		defer close(w.forwarded)
		// 等舊房間的訊息送完，避免新舊戰鬥的訊息交錯。
		if previous != nil {
			<-previous
		}
		s.forward(s.ctx, w.sub, w.leaving)
	})
}

// close 離開房間，之後不再加入新房間。held 回報房間是否保留角色等待重連。
func (s *session) close() (held bool) {
	s.mu.Lock()
	s.closed = true
	w := s.watching
	s.mu.Unlock()
	if w == nil {
		return false
	}
	close(w.leaving)
	// 連線的 context 已取消；房間不是進行中就是已關閉，會立即返回。
	held, _ = w.room.Leave(context.Background(), w.sub)
	return held
}

// current 回傳正在觀看的房間，沒有時回傳 nil。
func (s *session) current() *watching {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.watching
}

// fighting 回報觀看中的戰鬥是否尚未分出勝負。
func (s *session) fighting() bool {
	w := s.current()
	if w == nil {
		return false
	}
	select {
	case <-w.room.Over():
		return false
	case <-w.room.Done():
		return false
	default:
		return true
	}
}

func (s *session) setPreference(style string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.style = style
}

// settle 把戰鬥結果存進帳號的角色。
func (g *Gateway) settle(accountID int64) battle.Settle {
	return func(ctx context.Context, r battle.Result) (battle.Settlement, error) {
		gain := account.Gain{
			WeaponID: r.WeaponID, Proficiency: r.Hits,
			Wear: account.Wear{EquipmentID: r.EquipmentID, Amount: r.Wear, Broken: r.Broken},
			Exp:  r.Reward.Exp, Coins: r.Reward.Coins, Items: r.Reward.Items, Used: r.Used, Unlocks: r.Unlocks,
			Kills: r.Kills, EventKill: r.EventKill,
			Record: account.Record{
				HighestFloor: r.Cleared, Damage: r.Tally.Damage, Taken: r.Tally.Taken,
				Parries: r.Tally.Parries, Switches: r.Tally.Switches,
			},
		}
		if r.Cleared > 0 {
			gain.Record.Clears = 1
		}
		if r.Wiped {
			gain.Record.Wipes = 1
		}
		p, err := g.characters.Settle(ctx, accountID, gain)
		if err != nil {
			return battle.Settlement{}, err
		}
		out := battle.Settlement{
			Exp: gain.Exp, Coins: gain.Coins, Proficiency: gain.Proficiency,
			Level: p.Level, LevelsGained: p.LevelsGained, PointsGained: p.PointsGained,
			Items: g.itemList(withBonus(gain.Items, p.Bonus)), Used: g.itemList(gain.Used), Unlocked: []string{},
		}
		for _, id := range p.Unlocked {
			out.Unlocked = append(out.Unlocked, g.content.Skills[id].Name)
		}
		out.Broken = p.Broken
		return out, nil
	}
}

// withBonus 回傳 items 加上 bonus 的副本。
func withBonus(items, bonus map[string]int) map[string]int {
	out := map[string]int{}
	maps.Copy(out, items)
	for id, n := range bonus {
		out[id] += n
	}
	return out
}

// itemList 依道具 ID 順序列出道具名稱與數量。
func (g *Gateway) itemList(items map[string]int) []battle.ItemGain {
	out := []battle.ItemGain{}
	for _, id := range slices.Sorted(maps.Keys(items)) {
		out = append(out, battle.ItemGain{Name: g.content.Items[id].Name, Quantity: items[id]})
	}
	return out
}

func (s *session) setStyle(ctx context.Context, req request) error {
	var data reportStyle
	if err := decodeStrict(req.Data, &data); err != nil {
		return s.fail(ctx, req.Seq, codeInvalidData, "report.style 只接受 style")
	}
	if _, ok := s.gateway.content.Styles[data.Style]; !ok {
		return s.fail(ctx, req.Seq, codeInvalidData, "未知的戰報風格")
	}
	w := s.current()
	if w == nil {
		return s.fail(ctx, req.Seq, codeNoBattle, "尚未開始戰鬥")
	}
	s.setPreference(data.Style)
	if err := w.room.SetStyle(ctx, w.sub, data.Style); err != nil && !errors.Is(err, battle.ErrClosed) {
		return fmt.Errorf("切換戰報風格: %w", err)
	}
	return nil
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
	case <-s.gateway.drain.Done(): // 閘道關閉時房間一併結束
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

// InRun 回報帳號是否正在爬塔：從出發到回城或全滅，整備點也算。
func (g *Gateway) InRun(accountID int64) bool {
	g.mu.Lock()
	t, ok := g.trips[accountID]
	g.mu.Unlock()
	if !ok {
		return false
	}
	select {
	case <-t.room.Over():
		return false
	default:
		return true
	}
}

// instant 回傳讓房間立即打完每一關的選項；Live 時不加。
func (g *Gateway) instant() battle.Option {
	if g.opts.Live {
		return func(*battle.Room) {}
	}
	return battle.WithInstant()
}
