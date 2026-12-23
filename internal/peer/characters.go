package peer

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/gateway"
)

// 隊長可以請隊員的瀏覽器執行的事（frame.Method）。
const (
	callCharacter = "character" // 回傳 account.Character
	callEquip     = "equip"     // 換裝，回傳更新後的 account.Character
	callSettle    = "settle"    // 結算一關
	callRun       = "run"       // 保存一趟爬塔的紀錄
	callClear     = "clear"     // 保存首次通過樓層 BOSS 的紀錄
)

// callTimeout 是等待隊員的瀏覽器回覆的時限；期間戰鬥房間可能停下來等。
const callTimeout = 4 * time.Second

var errGuestGone = errors.New("隊員已經離線")

type equipParams struct {
	EquipmentID int64        `json:"equipment_id"`
	Slot        account.Slot `json:"slot"`
}

// 以下三種內容以編號辨識，隊長沒收到回覆時會重送，隊員同一個編號只處理一次。
type settleParams struct {
	ID   string       `json:"id"`
	Gain account.Gain `json:"gain"`
}

type runParams struct {
	ID  string           `json:"id"`
	Run account.TowerRun `json:"run"`
}

type clearParams struct {
	Floor   int                 `json:"floor"`
	Members []account.RunMember `json:"members"`
}

// member 是隊長保存的隊員資料，離線期間仍保留。
type member struct {
	// character 是隊員角色的副本。隊員爬塔期間不能更動角色，所以能據此算出結算結果，
	// 不必等對方回覆。
	character account.Character
	known     bool
	// outbox 是對方還沒確認的內容，依送出順序。
	outbox []*parcel
}

type parcel struct {
	method string
	params any
}

// 隊長端。

// member 回傳帳號的資料；需持有 n.mu。
func (n *Node) member(accountID int64) *member {
	m := n.members[accountID]
	if m == nil {
		m = &member{}
		n.members[accountID] = m
	}
	return m
}

// request 送出請求，收到回覆時呼叫 done；需持有 n.mu。
func (n *Node) request(g *guest, method string, params any, done func(frame)) (id int64) {
	g.lastCall++
	g.calls[g.lastCall] = done
	n.sendFrame(g.link, frame{Type: frameCall, ID: g.lastCall, Method: method, Data: encode(params)})
	return g.lastCall
}

// deliver 送出必須送達的內容：對方不在線上時，等重新連上再送。需持有 n.mu。
func (n *Node) deliver(accountID int64, method string, params any) {
	p := &parcel{method: method, params: params}
	m := n.member(accountID)
	m.outbox = append(m.outbox, p)
	if g := n.guests[accountID]; g != nil {
		n.post(g, p)
	}
}

func (n *Node) post(g *guest, p *parcel) {
	n.request(g, p.method, p.params, func(f frame) {
		if f.Error != "" {
			slog.Error("隊員無法保存，重新連上後再送一次", "method", p.method, "error", f.Error)
			return
		}
		m := n.member(g.accountID)
		m.outbox = slices.DeleteFunc(m.outbox, func(other *parcel) bool { return other == p })
	})
}

// resend 在隊員重新連上後補送還沒確認的內容；需持有 n.mu。
func (n *Node) resend(g *guest) {
	for _, p := range n.member(g.accountID).outbox {
		n.post(g, p)
	}
}

// call 請隊員執行一件事並等待結果。不可在持有 n.mu 時呼叫。
func (n *Node) call(ctx context.Context, accountID int64, method string, params, result any) error {
	n.mu.Lock()
	g := n.guests[accountID]
	if g == nil {
		n.mu.Unlock()
		return errGuestGone
	}
	reply := make(chan frame, 1)
	id := n.request(g, method, params, func(f frame) { reply <- f })
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		delete(g.calls, id)
	}()

	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	select {
	case f := <-reply:
		switch {
		case f.Input:
			return &account.InputError{Message: f.Error}
		case f.Error == account.ErrNoCharacter.Error():
			return account.ErrNoCharacter
		case f.Error != "":
			return fmt.Errorf("隊員回報錯誤: %s", f.Error)
		}
		if err := json.Unmarshal(f.Data, result); err != nil {
			return fmt.Errorf("解析隊員的回覆: %w", err)
		}
		return nil
	case <-g.gone:
		return errGuestGone
	case <-ctx.Done():
		return fmt.Errorf("等待隊員回覆: %w", ctx.Err())
	}
}

// Characters 回傳給本機閘道使用的角色存取：自己的讀寫本機存檔，隊員的向對方的瀏覽器請求。
func (n *Node) Characters() gateway.Characters { return characters{node: n} }

type characters struct{ node *Node }

func (c characters) local(accountID int64) bool { return accountID == c.node.cfg.Self.Account.ID }

func (c characters) Get(ctx context.Context, accountID int64) (account.Sheet, error) {
	if c.local(accountID) {
		return c.node.cfg.Characters.Get(ctx, accountID)
	}
	return c.fetch(ctx, accountID, callCharacter, struct{}{})
}

func (c characters) Equip(ctx context.Context, accountID, equipmentID int64, slot account.Slot) (account.Sheet, error) {
	if c.local(accountID) {
		return c.node.cfg.Characters.Equip(ctx, accountID, equipmentID, slot)
	}
	return c.fetch(ctx, accountID, callEquip, equipParams{EquipmentID: equipmentID, Slot: slot})
}

// fetch 執行會回傳隊員角色的請求，檢查內容後更新副本。
func (c characters) fetch(ctx context.Context, accountID int64, method string, params any) (account.Sheet, error) {
	n := c.node
	var raw account.Character
	if err := n.call(ctx, accountID, method, params, &raw); err != nil {
		return account.Sheet{}, fmt.Errorf("取得隊員的角色: %w", err)
	}
	sheet, err := n.cfg.Characters.Inspect(raw)
	if err != nil {
		return account.Sheet{}, fmt.Errorf("隊員的角色資料不正確: %w", err)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	m := n.member(accountID)
	m.character, m.known = clone(raw), true
	return sheet, nil
}

func (c characters) Settle(ctx context.Context, accountID int64, g account.Gain) (account.Progress, error) {
	n := c.node
	if c.local(accountID) {
		return n.cfg.Characters.Settle(ctx, accountID, g)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	m := n.member(accountID)
	if !m.known {
		return account.Progress{}, errors.New("沒有隊員的角色資料")
	}
	progress := n.cfg.Characters.Preview(&m.character, g)
	n.deliver(accountID, callSettle, settleParams{ID: rand.Text(), Gain: g})
	return progress, nil
}

// clone 複製角色，之後的修改不影響原本的資料。
func clone(c account.Character) account.Character {
	var out account.Character
	if err := json.Unmarshal(encode(c), &out); err != nil {
		slog.Error("複製角色失敗", "error", err)
	}
	return out
}

// Runs 回傳給本機閘道使用的爬塔紀錄：存進本機，也交給每位隊員各自保存。
func (n *Node) Runs() gateway.RunRecorder { return runs{node: n} }

type runs struct{ node *Node }

func (r runs) Record(ctx context.Context, run account.TowerRun) error {
	id := rand.Text()
	r.share(run.Members, func(accountID int64, members []account.RunMember) {
		theirs := run
		theirs.Members = members
		r.node.deliver(accountID, callRun, runParams{ID: id, Run: theirs})
	})
	return r.node.cfg.Runs.Record(ctx, run)
}

func (r runs) RecordFirstClear(ctx context.Context, floor int, members []account.RunMember) error {
	r.share(members, func(accountID int64, members []account.RunMember) {
		r.node.deliver(accountID, callClear, clearParams{Floor: floor, Members: members})
	})
	return r.node.cfg.Runs.RecordFirstClear(ctx, floor, members)
}

// share 對每位隊員呼叫 send，members 裡的帳號改成對方看到的編號：自己與本機玩家的編號相同，其他人為 0。
func (r runs) share(members []account.RunMember, send func(accountID int64, members []account.RunMember)) {
	self := r.node.cfg.Self.Account.ID
	r.node.mu.Lock()
	defer r.node.mu.Unlock()
	for _, target := range members {
		if target.AccountID == self {
			continue
		}
		view := slices.Clone(members)
		for i := range view {
			if view[i].AccountID == target.AccountID {
				view[i].AccountID = self // 每份存檔的本機玩家都是同一個編號
			} else {
				view[i].AccountID = 0
			}
		}
		send(target.AccountID, view)
	}
}

// 隊員端。

// serveHost 依序處理隊長送來的訊息。請求與畫面更新的先後不變，頁面看到結算時存檔已經更新。
func (n *Node) serveHost(l *link) {
	for {
		f, ok := l.inbox.next()
		if !ok {
			n.lostHost(l)
			return
		}
		if f.Type == frameCall {
			n.answer(l, f) // 連線已中斷時仍要執行，對方重送時會略過
			continue
		}
		n.mu.Lock()
		if n.remote != nil && n.remote.link == l {
			n.fromHost(l, f)
		}
		n.mu.Unlock()
	}
}

// lostHost 在與隊長的連線結束後呼叫；已經主動離開時無作用。
func (n *Node) lostHost(l *link) {
	n.mu.Lock()
	defer n.mu.Unlock()
	switch {
	case n.remote == nil || n.remote.link != l:
	case n.remote.run:
		n.reconnect()
	default:
		n.hostGone(reasonLost)
	}
}

// answer 執行隊長的請求並回覆。
func (n *Node) answer(l *link, f frame) {
	// 重新連線時，舊連線剩下的請求可能還在執行；不同時處理才能正確略過重複的內容。
	n.performing.Lock()
	defer n.performing.Unlock()
	reply := frame{Type: frameReply, ID: f.ID}
	result, err := n.perform(f)
	if err == nil {
		reply.Data, err = json.Marshal(result)
	}
	if err != nil {
		var input *account.InputError
		reply.Error, reply.Input = err.Error(), errors.As(err, &input)
		if reply.Input {
			reply.Error = input.Message
		} else {
			slog.Error("執行隊長的請求失敗", "method", f.Method, "error", err)
		}
	}
	n.sendFrame(l, reply)
}

func (n *Node) perform(f frame) (any, error) {
	ctx, self := n.ctx, n.cfg.Self.Account.ID
	characters := n.cfg.Characters
	switch f.Method {
	case callCharacter:
		sheet, err := characters.Get(ctx, self)
		if errors.Is(err, account.ErrNoCharacter) {
			return nil, account.ErrNoCharacter
		}
		return sheet.Character, err
	case callEquip:
		p, err := params[equipParams](f)
		if err != nil {
			return nil, err
		}
		sheet, err := characters.Equip(ctx, self, p.EquipmentID, p.Slot)
		return sheet.Character, err
	case callSettle:
		p, err := params[settleParams](f)
		if err != nil {
			return nil, err
		}
		return nil, characters.SettleOnce(ctx, self, p.ID, p.Gain)
	case callRun:
		p, err := params[runParams](f)
		if err != nil || n.recorded[p.ID] {
			return nil, err
		}
		if err := n.cfg.Runs.Record(ctx, p.Run); err != nil {
			return nil, err
		}
		n.recorded[p.ID] = true
		return nil, nil
	case callClear:
		p, err := params[clearParams](f)
		if err != nil {
			return nil, err
		}
		return nil, n.cfg.Runs.RecordFirstClear(ctx, p.Floor, p.Members)
	default:
		return nil, fmt.Errorf("不支援 %q", f.Method)
	}
}

func params[T any](f frame) (T, error) {
	var out T
	if err := json.Unmarshal(f.Data, &out); err != nil {
		return out, fmt.Errorf("解析請求: %w", err)
	}
	return out, nil
}
