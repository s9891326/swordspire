package peer

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/party"
	"github.com/s9891326/swordspire/internal/pipe"
)

// guest 是連到本機閘道的隊員。
type guest struct {
	link      *link
	accountID int64 // 只在本機有意義，同一把公鑰固定使用同一個
	conn      *pipe.Pipe
	gone      chan struct{} // 連線中斷時關閉
	lastCall  int64
	calls     map[int64]func(frame) // 等待中的請求收到回覆時的處理，呼叫時持有 Node.mu
}

// handing 是進行中的隊長轉移。
type handing struct {
	link  *link
	seq   int64
	timer *time.Timer
}

// guestMessages 是隊員可以送給隊長閘道的操作；其餘由隊長在自己的頁面操作。
var guestMessages = map[string]bool{
	typePartyJoin: true, typePartyLeave: true, typePartyMode: true, "chat.send": true, "report.style": true,
	typeRunMode: true, typeRunRefill: true, "run.potion": true, "run.equip": true,
}

// 以下方法需持有 n.mu。

// welcome 讓確認過身分的隊員連上本機閘道。
func (n *Node) welcome(l *link) {
	id, ok := n.accounts[string(l.key)]
	if !ok {
		id = n.cfg.Self.Account.ID + int64(len(n.accounts)) + 1
		n.accounts[string(l.key)] = id
	}
	g := &guest{link: l, accountID: id, gone: make(chan struct{}), calls: map[int64]func(frame){}}
	g.conn = pipe.New(func(data []byte) error {
		n.cfg.Network.Send(l.id, wrapGame(data))
		return nil
	}, func(int, string) { go n.expel(l) }) // 可能在持有 n.mu 時呼叫
	l.guest = g
	n.guests[id] = g
	n.resend(g)
	name := fmt.Sprintf("guest-%d", id)
	go n.gateway.Serve(n.ctx, g.conn, account.Identity{Account: account.Account{ID: id, Username: name}, SessionID: name})
}

// dropGuest 在隊員的連線結束後清理。
func (n *Node) dropGuest(g *guest) {
	g.conn.Hangup()
	close(g.gone)
	if n.guests[g.accountID] == g {
		delete(n.guests, g.accountID)
	}
	if n.handing != nil && n.handing.link == g.link {
		n.cancelTransfer("對方已經離線，隊長沒有改變")
	}
}

// fromGuest 處理隊員送來的訊息。
func (n *Node) fromGuest(l *link, f frame) {
	switch f.Type {
	case frameGame:
		var req request
		if json.Unmarshal(f.Data, &req) != nil || !guestMessages[req.Type] {
			n.sendGame(l, encode(response{
				Type: typeError, Seq: req.Seq, Data: errorData{Code: "not_leader", Message: party.ErrNotLeader.Error()},
			}))
			return
		}
		l.guest.conn.Receive(f.Data)
	case frameReply:
		if done := l.guest.calls[f.ID]; done != nil {
			delete(l.guest.calls, f.ID)
			done(f)
		}
	case frameMoved:
		if n.handing != nil && n.handing.link == l {
			n.moved(f)
		}
	}
}

// stopHosting 停止接受隊員並讓現有的隊員離開。
func (n *Node) stopHosting() {
	if n.code == "" {
		return
	}
	for _, l := range n.links {
		n.sendFrame(l, frame{Type: frameBye, Reason: party.ReasonDisbanded})
	}
	n.code = ""
	n.closeLinks()
}

// closeLinks 中斷所有連線並停止配對。
func (n *Node) closeLinks() {
	if n.handing != nil {
		n.handing.timer.Stop()
		n.handing = nil
	}
	for id, l := range n.links {
		delete(n.links, id)
		l.stop()
		if l.guest != nil {
			n.dropGuest(l.guest)
		}
	}
	n.cfg.Network.Leave()
}

// transfer 請隊員接任隊長。對方重建隊伍後，其他人與自己才改連過去。
func (n *Node) transfer(req request) {
	var data struct {
		MemberID string `json:"member_id"`
	}
	if json.Unmarshal(req.Data, &data) != nil || data.MemberID == "" {
		n.fail(req.Seq, "invalid_data", "party.transfer 需要 member_id")
		return
	}
	if n.handing != nil {
		n.fail(req.Seq, "transfer_failed", "正在轉移隊長，請稍候")
		return
	}
	h, err := n.gateway.Handover(n.cfg.Self.Account.ID, data.MemberID)
	if err != nil {
		n.fail(req.Seq, "transfer_failed", err.Error())
		return
	}
	g := n.guests[h.AccountID]
	if g == nil {
		n.fail(req.Seq, "transfer_failed", party.ErrNoMember.Error())
		return
	}
	pending := &handing{link: g.link, seq: req.Seq}
	pending.timer = time.AfterFunc(transferTimeout, func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		if n.handing == pending {
			n.cancelTransfer("對方沒有回應，隊長沒有改變")
		}
	})
	n.handing = pending
	n.sendFrame(g.link, frame{Type: frameTransfer, Data: encode(handoverData{
		Name: h.Info.Name, Description: h.Info.Description, Floor: h.Floor,
	})})
}

// handoverData 是新隊長重建隊伍需要的內容。
type handoverData struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Floor       int    `json:"floor"`
}

func (n *Node) cancelTransfer(message string) {
	n.handing.timer.Stop()
	n.fail(n.handing.seq, "transfer_failed", message)
	n.handing = nil
}

// moved 在新隊長建好隊伍後，讓所有人改連過去。
func (n *Node) moved(f frame) {
	code, ok := party.ParseCode(f.Code)
	if !ok {
		n.cancelTransfer("對方無法接任隊長，隊長沒有改變")
		return
	}
	for _, l := range n.links {
		if l.guest != nil && l != n.handing.link {
			n.sendFrame(l, frame{Type: frameMove, Code: code})
		}
	}
	n.code = ""
	n.closeLinks()
	n.follow(code)
	n.inject(typePartyLeave, struct{}{}) // 之後的隊伍狀態由 fromLocal 忽略
}

// expel 在閘道中斷隊員的連線時執行。
func (n *Node) expel(l *link) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.links[l.id] == l {
		n.sendFrame(l, frame{Type: frameBye, Reason: reasonLost})
		n.drop(l)
	}
}
