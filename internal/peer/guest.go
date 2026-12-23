package peer

import (
	"encoding/json"

	"github.com/s9891326/swordspire/internal/party"
)

// remote 是正在加入或已加入的別人的隊伍。
type remote struct {
	code string
	// seq 與 message 是頁面的 party.join，連上後原樣送給隊長的閘道，錯誤回應才對得上。
	seq     int64
	message []byte
	// follow 為 true 代表隊長轉移後自動改連，頁面還顯示著舊隊伍。
	follow bool
	link   *link // 確認身分後的隊長；之前為 nil
	joined bool  // 隊長的閘道已接受加入
	run    bool  // 隊伍正在爬塔；斷線後等待接回時仍為 true
	tries  int   // 爬塔中斷線後已經嘗試連線的次數
}

// maxTries 次連線的總時間約等於戰鬥房間保留位置的時限（60 秒），每次的時限由頁面決定。
const maxTries = 2

// takeover 是自己被指定為新隊長，正在本機建立隊伍。
type takeover struct {
	link  *link // 原本的隊長
	floor int
}

// JoinFailed 在頁面無法連上隊長時呼叫，message 說明原因與可以嘗試的做法。
func (n *Node) JoinFailed(message string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	r := n.remote
	switch {
	case r == nil || r.link != nil:
	case r.run:
		n.reconnect()
	default:
		n.joinFailed(message)
	}
}

// 以下方法需持有 n.mu。

// join 開始加入 req 指定的隊伍，結果之後以 party.state 或 error 回報。
func (n *Node) join(req request, message []byte) {
	var data struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(req.Data, &data) // 格式錯誤時邀請碼是空的
	code, ok := party.ParseCode(data.Code)
	if !ok {
		n.fail(req.Seq, "party_not_found", party.ErrNotFound.Error())
		return
	}
	n.mode = nil // 新隊伍從預設的模式開始
	n.remote = &remote{code: code, seq: req.Seq, message: message}
	n.cfg.Network.Join(code)
}

// follow 改連新隊長的隊伍。
func (n *Node) follow(code string) {
	message := encode(response{Type: typePartyJoin, Seq: injected, Data: map[string]string{"code": code}})
	n.remote = &remote{code: code, seq: injected, message: message, follow: true}
	n.cfg.Network.Join(code)
}

// reconnect 在爬塔中斷線後重新連上隊長，接回保留的位置。
func (n *Node) reconnect() {
	r := n.remote
	tries := r.tries + 1
	if r.joined {
		tries = 1
	}
	if tries > maxTries {
		n.joinFailed("")
		return
	}
	n.remote = nil
	n.closeLinks()
	n.follow(r.code)
	n.remote.run, n.remote.tries = true, tries
}

// enter 在確認隊長的身分後，請隊長的閘道讓自己加入。
func (n *Node) enter(l *link) {
	r := n.remote
	if r == nil || r.link != nil {
		n.drop(l)
		return
	}
	r.link = l
	l.inbox = newInbox()
	go n.serveHost(l)
	n.cfg.Network.Joined()
	if n.refill != nil {
		n.sendGame(l, encode(response{Type: typeRunRefill, Seq: injected, Data: n.refill}))
	}
	n.sendGame(l, r.message)
}

// fromHost 處理隊長送來的訊息。
func (n *Node) fromHost(l *link, f frame) {
	switch f.Type {
	case frameGame:
		n.fromHostGateway(l, f.Data)
	case frameBye:
		n.hostGone(f.Reason)
	case frameTransfer:
		var data handoverData
		if !n.remote.joined || n.takeover != nil || json.Unmarshal(f.Data, &data) != nil {
			n.sendFrame(l, frame{Type: frameMoved, Error: "無法接任"})
			return
		}
		n.takeover = &takeover{link: l, floor: data.Floor}
		n.inject(typePartyCreate, map[string]any{"public": false, "name": data.Name, "description": data.Description})
	case frameMove:
		if code, ok := party.ParseCode(f.Code); ok && n.remote.joined {
			n.leaveRemote()
			n.follow(code)
		}
	}
}

// fromHostGateway 處理隊長閘道的訊息，多數原樣交給頁面。
func (n *Node) fromHostGateway(l *link, data []byte) {
	if state, ok := parseState(data); ok {
		n.party = state.Party
		if state.Party == nil {
			n.leaveRemote()
		} else {
			n.enterState(l, state.Party.InBattle)
		}
	} else if e, ok := parseError(data); ok {
		// 接回時位置還在，不必重新加入；隊伍狀態由閘道另外送出。
		if n.remote.run && e.Seq == injected && e.Data.Code == "in_party" {
			return
		}
		if !n.remote.joined && e.Seq == n.remote.seq {
			n.joinFailed(e.Data.Message)
			return
		}
		if e.Seq == injected {
			return
		}
	}
	n.toUI(data)
}

// enterState 依隊長送來的隊伍狀態更新自己是否已加入、是否在爬塔。
func (n *Node) enterState(l *link, inBattle bool) {
	r := n.remote
	if !r.joined {
		r.joined = true
		if r.follow && !r.run && n.mode != nil {
			n.sendGame(l, encode(response{Type: typePartyMode, Seq: injected, Data: n.mode}))
		}
	}
	if inBattle && !r.run {
		n.cfg.Network.Remember(r.code)
	}
	if !inBattle && r.run {
		n.cfg.Network.Remember("")
	}
	r.run = inBattle
}

// joinFailed 放棄加入並告訴頁面原因。
func (n *Node) joinFailed(message string) {
	r := n.remote
	n.leaveRemote()
	if r.run {
		n.tell(reasonLost)
		return
	}
	if r.follow {
		n.tell(reasonLost)
		n.fail(0, "join_failed", "連不上新隊長："+message)
		return
	}
	n.fail(r.seq, "join_failed", message)
}

// hostGone 在隊長結束隊伍或斷線後回到自己的城鎮。
func (n *Node) hostGone(reason party.Reason) {
	if !n.remote.joined {
		n.joinFailed("隊長已經離線")
		return
	}
	n.leaveRemote()
	n.tell(reason)
}

// leaveRemote 中斷與隊長的連線，不通知頁面；沒有加入別人的隊伍時無作用。
func (n *Node) leaveRemote() {
	if n.remote == nil {
		return
	}
	if n.remote.run {
		n.cfg.Network.Remember("")
	}
	n.remote, n.takeover = nil, nil
	n.closeLinks()
}

// takeOver 在本機的隊伍建好後成為新隊長。
func (n *Node) takeOver(code string) {
	t := n.takeover
	n.sendFrame(t.link, frame{Type: frameMoved, Code: code})
	n.leaveRemote()
	if t.floor != 1 {
		n.inject(typePartyFloor, map[string]int{"floor": t.floor})
	}
	if n.mode != nil {
		n.inject(typePartyMode, n.mode)
	}
}
