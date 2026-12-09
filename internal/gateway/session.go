package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
	case typeRunMode, typeRunPotion, typeRunEquip, typeRunContinue, typeRunReturn, typeRunAdvance, typeRunRetreat:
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
	room, seeds, err := s.gateway.newRoom([]battle.Hero{hero}, []int64{s.accountID}, floor)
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
