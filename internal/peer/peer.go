// Package peer 讓靜態網頁版的玩家連到隊長的瀏覽器組隊（docs/requirements/08-static-web.md 的 WEB-06）。
//
// 每位玩家的瀏覽器各執行一個 Node，介於頁面與本機的閘道之間。沒有組隊或自己是隊長時，
// 頁面的訊息交給本機閘道；加入別人的隊伍後，改為轉送給隊長的 Node，由隊長的閘道處理。
// 瀏覽器之間的連線由頁面建立，這裡只透過 Network 收發文字。
package peer

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/gateway"
	"github.com/s9891326/swordspire/internal/party"
	"github.com/s9891326/swordspire/internal/pipe"
)

// Network 是頁面提供的連線能力。方法不可阻塞，也不可在返回前回頭呼叫 Node。
type Network interface {
	// Host 開始以邀請碼接受隊員的連線，Join 開始尋找使用這個邀請碼的隊長。
	// 連上的對方以 Node.LinkOpened 通知，Join 找不到時以 Node.JoinFailed 通知。
	Host(code string)
	Join(code string)
	// Joined 表示已經連上隊長，不必再計算逾時。
	Joined()
	// Leave 停止配對並中斷所有連線；已送出的訊息仍會盡量送達。
	Leave()
	Send(link int, data []byte)
	Close(link int)
	// Remember 記住爬塔中的隊伍，重新整理網頁後以 Node.Resume 接回；空字串代表不必再接回。
	Remember(code string)
}

// Gateway 是本機的遊戲閘道。
type Gateway interface {
	Serve(ctx context.Context, conn gateway.Conn, identity account.Identity)
	InRun(accountID int64) bool
	Handover(accountID int64, memberID string) (party.Handover, error)
}

// Config 是 Node 的組成，所有欄位必填。
type Config struct {
	Network Network
	// Version 是遊戲版本，不同版本不能組隊。
	Version string
	// Key 代表這份存檔的身分。
	Key ed25519.PrivateKey
	// Self 是本機玩家在本機閘道的身分。
	Self       account.Identity
	Characters *account.Characters
	// Runs 保存本機玩家的爬塔紀錄。
	Runs gateway.RunRecorder
	// FriendNetwork 與 FriendStore 是好友功能使用的連線與存檔，見 friends.go。
	FriendNetwork FriendNetwork
	FriendStore   FriendStore
}

// 頁面與閘道之間由 Node 處理的訊息，定義見 internal/gateway/protocol.go。
const (
	typeError         = "error"
	typeBattleStart   = "battle.start"
	typePartyState    = "party.state"
	typePartyCreate   = "party.create"
	typePartyJoin     = "party.join"
	typePartyLeave    = "party.leave"
	typePartyMode     = "party.mode"
	typePartyFloor    = "party.floor"
	typePartyTransfer = "party.transfer"
	typeRunMode       = "run.mode"
	typeRunRefill     = "run.refill"
	typeFriendInvite  = "friend.invite"
	typeFriendInvited = "friend.invited"
	typeFriendChanged = "friend.changed"

	typeFriendInvitation = "friend.invitation"
)

// 只由 Node 送出的隊伍狀態原因；其餘見 party.Reason。
const (
	// reasonLost 表示和隊長的連線中斷。
	reasonLost party.Reason = "lost"
)

// injected 是 Node 代替頁面送給閘道的訊息使用的 seq，它的錯誤回應不轉給頁面。
// 閘道只接受正整數，取頁面遞增不到的大數。
const injected = 1 << 62

// transferTimeout 是等待新隊長建立隊伍的時限。
const transferTimeout = 15 * time.Second

type request struct {
	Type string          `json:"type"`
	Seq  int64           `json:"seq"`
	Data json.RawMessage `json:"data"`
}

type response struct {
	Type string `json:"type"`
	Seq  int64  `json:"seq,omitempty"`
	Data any    `json:"data"`
}

type errorData struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Node 是一個瀏覽器在隊伍連線中的端點。
type Node struct {
	cfg     Config
	gateway Gateway
	ctx     context.Context // 結束時所有隊員的連線也結束

	mu sync.Mutex // 保護以下欄位；持有時只呼叫不會阻塞的方法
	// ui 是頁面目前的連線，local 是替它開啟的本機閘道連線。
	ui    gateway.Conn
	local *pipe.Pipe
	links map[int]*link
	// party 是頁面目前看到的隊伍，沒有隊伍時為 nil。
	party *partyInfo
	// refill 與 mode 是頁面最後設定的自動補給與戰鬥模式，換主機後要重送。
	refill, mode json.RawMessage

	// 當隊長時的狀態，見 host.go。
	code     string // 本機隊伍的邀請碼，空字串代表沒有隊伍
	accounts map[string]int64
	guests   map[int64]*guest
	handing  *handing
	// members 是隊員的角色副本與尚未送達的內容，隊員離線後仍保留。
	members map[int64]*member

	// 當隊員時的狀態，見 guest.go。
	remote   *remote
	takeover *takeover
	// resume 是重新整理網頁前正在爬塔的隊伍，頁面連上後接回。
	resume string
	// 好友的狀態，見 friends.go。
	friends     []*Friend
	friendLinks map[int]*friendLink
	relays      bool          // 中繼站可以使用
	profile     friendProfile // 最後告訴好友的內容
	inviting    *inviting
	// savingFriends 讓寫入依序進行，在 mu 之前取得。
	savingFriends sync.Mutex

	// performing 讓隊長的請求一次只執行一個，同時保護 recorded。
	performing sync.Mutex
	// recorded 是已保存的爬塔紀錄編號，隊長重送時略過。
	recorded map[string]bool
}

// New 建立 Node。使用前需以 Attach 設定閘道。
func New(ctx context.Context, cfg Config) *Node {
	return &Node{
		cfg: cfg, ctx: ctx, links: map[int]*link{}, accounts: map[string]int64{}, guests: map[int64]*guest{},
		members: map[int64]*member{}, recorded: map[string]bool{},
		friendLinks: map[int]*friendLink{},
	}
}

// Attach 設定本機閘道；閘道需使用 Node.Characters 才能讀取隊員的角色。
func (n *Node) Attach(g Gateway) { n.gateway = g }

// Connect 服務頁面的即時連線到它中斷為止；新的連線會取代舊的。
func (n *Node) Connect(ctx context.Context, ui gateway.Conn) {
	var local *pipe.Pipe
	local = pipe.New(func(data []byte) error {
		n.fromLocal(local, data)
		return nil
	}, func(code int, reason string) { _ = ui.Close(code, reason) })

	n.mu.Lock()
	n.leaveRemote()
	if !n.gateway.InRun(n.cfg.Self.Account.ID) {
		n.stopHosting() // 閘道會讓舊連線離開城鎮裡的隊伍
	}
	n.ui, n.local, n.party, n.inviting = ui, local, nil, nil
	n.watchFriends()
	if n.resume != "" {
		n.cfg.Network.Remember(n.resume)
		n.follow(n.resume)
		n.remote.run, n.remote.tries, n.resume = true, 1, ""
	}
	n.mu.Unlock()

	go func() {
		defer local.Hangup()
		for {
			data, err := ui.Read(ctx)
			if err != nil {
				return
			}
			n.fromUI(local, data)
		}
	}()
	n.gateway.Serve(ctx, local, n.cfg.Self)

	n.mu.Lock()
	defer n.mu.Unlock()
	if n.local != local {
		return
	}
	n.ui, n.local = nil, nil
	n.leaveRemote()
	n.stopHosting()
}

// Busy 回報本機玩家是否正在別人的隊伍裡爬塔，包含斷線後等待接回的期間。
func (n *Node) Busy() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.remote != nil && n.remote.run
}

// Resume 在重新整理網頁後接回 code 的隊伍，需在頁面呼叫 Connect 之前呼叫。
func (n *Node) Resume(code string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if code, ok := party.ParseCode(code); ok {
		n.resume = code
	}
}

// fromUI 決定頁面的訊息交給誰處理。
func (n *Node) fromUI(local *pipe.Pipe, data []byte) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.local != local {
		return
	}
	var req request
	if json.Unmarshal(data, &req) != nil {
		local.Receive(data) // 由閘道回報格式錯誤
		return
	}
	switch req.Type {
	case typeRunRefill:
		n.refill = req.Data
		local.Receive(data) // 回到自己的城鎮後仍要沿用
		if n.remote != nil && n.remote.joined {
			n.sendGame(n.remote.link, data)
		}
		return
	case typePartyMode, typeRunMode:
		n.mode = req.Data
	case typeFriendInvite:
		n.inviteFriend(req)
		return
	}
	if n.remote != nil && n.remote.run && !n.remote.joined && req.Type != typePartyLeave {
		return // 重新連線期間的操作沒有對象；離開隊伍代表放棄接回
	}
	if n.remote != nil && n.remote.joined {
		n.sendGame(n.remote.link, data)
		return
	}
	if n.remote != nil {
		// 還在尋找隊長時改做別的事，代表放棄加入。
		switch req.Type {
		case typePartyLeave:
			n.leaveRemote()
			n.tell(party.ReasonLeft)
			return
		case typePartyJoin, typePartyCreate, typeBattleStart:
			n.leaveRemote()
		}
	}
	switch {
	case req.Type == typePartyJoin && n.code == "" && !n.gateway.InRun(n.cfg.Self.Account.ID):
		n.join(req, data)
	case req.Type == typePartyTransfer && n.code != "":
		n.transfer(req)
	default:
		local.Receive(data)
	}
}

// fromLocal 把本機閘道的訊息交給頁面，並依隊伍狀態開始或停止接受隊員。
func (n *Node) fromLocal(local *pipe.Pipe, data []byte) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.local != local {
		return
	}
	if state, ok := parseState(data); ok {
		if n.takeover != nil && state.Party != nil {
			n.takeOver(state.Party.Code)
		}
		switch {
		case n.remote != nil:
			return // 換主機時離開舊隊伍的過程，頁面只看新的隊伍
		case state.Party == nil:
			n.stopHosting()
		case state.Party.Code != n.code:
			n.code = state.Party.Code
			n.cfg.Network.Host(n.code)
		}
		n.party = state.Party
		n.toUI(data)
		if n.party != nil {
			n.invitePending()
		}
		return
	} else if e, ok := parseError(data); ok && e.Seq == injected {
		slog.Warn("換主機時的操作失敗", "error", e.Data.Message)
		if n.takeover != nil {
			n.sendFrame(n.takeover.link, frame{Type: frameMoved, Error: e.Data.Message})
			n.takeover = nil
		}
		if n.inviting != nil {
			n.fail(n.inviting.seq, e.Data.Code, e.Data.Message)
			n.inviting = nil
		}
		return
	}
	n.toUI(data)
}

// 以下方法需持有 n.mu。

func (n *Node) toUI(data []byte) {
	if n.ui == nil {
		return
	}
	if err := n.ui.Write(n.ctx, data); err != nil {
		slog.Debug("寫入頁面失敗", "error", err)
	}
}

// tell 告訴頁面已經不在隊伍中與原因。
func (n *Node) tell(reason party.Reason) {
	n.party = nil
	n.toUI(encode(response{Type: typePartyState, Data: party.State{Reason: reason}}))
}

// fail 回報頁面的操作失敗。
func (n *Node) fail(seq int64, code, message string) {
	n.toUI(encode(response{Type: typeError, Seq: seq, Data: errorData{Code: code, Message: message}}))
}

// inject 代替頁面送訊息給本機閘道。
func (n *Node) inject(kind string, data any) {
	if n.local != nil {
		n.local.Receive(encode(response{Type: kind, Seq: injected, Data: data}))
	}
}

// partyState 是 party.state 中 Node 需要的部分。
type partyState struct {
	Party *partyInfo `json:"party"`
}

type partyInfo struct {
	Code     string            `json:"code"`
	Floor    int               `json:"floor"`
	Floors   []int             `json:"floors"` // 隊長可選的起始關
	InBattle bool              `json:"in_battle"`
	Members  []json.RawMessage `json:"members"`
}

// 閘道的訊息以 type 開頭；先比對開頭，避免解析每一則戰鬥訊息。
var (
	statePrefix = []byte(`{"type":"` + typePartyState + `"`)
	errorPrefix = []byte(`{"type":"` + typeError + `"`)
)

func parseState(data []byte) (partyState, bool) {
	var m struct {
		Data partyState `json:"data"`
	}
	ok := bytes.HasPrefix(data, statePrefix) && json.Unmarshal(data, &m) == nil
	return m.Data, ok
}

type errorMessage struct {
	Seq  int64     `json:"seq"`
	Data errorData `json:"data"`
}

func parseError(data []byte) (errorMessage, bool) {
	var m errorMessage
	ok := bytes.HasPrefix(data, errorPrefix) && json.Unmarshal(data, &m) == nil
	return m, ok
}

// encode 把由本套件組成的訊息轉成 JSON；內容都是可編碼的型別。
func encode(v any) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		slog.Error("編碼訊息失敗", "error", err)
	}
	return data
}
