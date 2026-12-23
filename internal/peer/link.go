package peer

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/party"
)

// 瀏覽器之間的訊息種類。雙方連上後先各送 hello 與 proof 確認身分，之後才能送其他訊息。
const (
	frameHello = "hello" // 角色、版本、公鑰與亂數
	frameProof = "proof" // 以私鑰簽署雙方的亂數
	frameGame  = "game"  // 閘道的訊息：隊員的操作，或隊長送出的狀態
	frameCall  = "call"  // 隊長請隊員的瀏覽器執行一件事
	frameReply = "reply"
	frameBye   = "bye" // 隊長結束隊伍

	frameTransfer = "transfer" // 隊長請隊員接任，由對方重建隊伍
	frameMoved    = "moved"    // 新隊長回報隊伍的邀請碼
	frameMove     = "move"     // 隊長通知其他人改連新隊長
)

const (
	roleHost  = "host"
	roleGuest = "guest"
)

const (
	nonceSize = 32
	// maxFrame 是單則訊息的位元組上限；最大的是裝備很多的角色資料。
	maxFrame = 4 << 20
	// maxLinks 是同時連入的上限，包含還沒確認身分與被拒絕的人。
	maxLinks = 16
)

type frame struct {
	Type    string          `json:"t"`
	Role    string          `json:"role,omitempty"`
	Version string          `json:"version,omitempty"`
	Key     []byte          `json:"key,omitempty"`
	Nonce   []byte          `json:"nonce,omitempty"`
	Sig     []byte          `json:"sig,omitempty"`
	ID      int64           `json:"id,omitempty"`     // call 與 reply 的對應編號
	Method  string          `json:"method,omitempty"` // call 要執行的事
	Code    string          `json:"code,omitempty"`   // 新隊伍的邀請碼
	Reason  party.Reason    `json:"reason,omitempty"`
	Error   string          `json:"error,omitempty"`
	Data    json.RawMessage `json:"d,omitempty"`
}

// link 是與另一個瀏覽器的連線。
type link struct {
	id    int
	role  string // 自己的角色
	nonce []byte
	// 對方的 hello；收到前 key 為 nil。
	key       ed25519.PublicKey
	peerNonce []byte
	proven    bool   // 已確認對方持有 key 的私鑰
	guest     *guest // 自己是隊長時對應的隊員
}

func (l *link) peerRole() string {
	if l.role == roleHost {
		return roleGuest
	}
	return roleHost
}

// transcript 是 signer 簽署的內容。包含雙方的公鑰與亂數，簽章不能挪到別的連線使用。
func transcript(signer string, signerKey, otherKey, signerNonce, otherNonce []byte) []byte {
	return bytes.Join([][]byte{[]byte("swordspire link v1 " + signer), signerKey, otherKey, signerNonce, otherNonce}, []byte{0})
}

// LinkOpened 在連上另一個瀏覽器時呼叫。
func (n *Node) LinkOpened(id int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	l := &link{id: id, nonce: make([]byte, nonceSize)}
	switch {
	case n.remote != nil && n.takeover == nil:
		l.role = roleGuest
	case n.code != "" && len(n.links) < maxLinks:
		l.role = roleHost
	default:
		n.cfg.Network.Close(id)
		return
	}
	_, _ = rand.Read(l.nonce) // 依文件不會回傳錯誤
	n.links[id] = l
	n.sendFrame(l, frame{Type: frameHello, Role: l.role, Version: n.cfg.Version, Key: n.publicKey(), Nonce: l.nonce})
}

// LinkClosed 在連線中斷時呼叫。
func (n *Node) LinkClosed(id int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	l := n.links[id]
	if l == nil {
		return
	}
	delete(n.links, id)
	if l.guest != nil {
		n.dropGuest(l.guest)
	}
	if n.remote != nil && n.remote.link == l {
		n.hostGone(reasonLost)
	}
}

// LinkText 處理對方送來的一則訊息，不會阻塞。
func (n *Node) LinkText(id int, data []byte) {
	n.mu.Lock()
	defer n.mu.Unlock()
	l := n.links[id]
	if l == nil {
		return
	}
	var f frame
	if len(data) > maxFrame || json.Unmarshal(data, &f) != nil {
		n.reject(l, "收到無法辨識的訊息")
		return
	}
	switch {
	case f.Type == frameHello && l.key == nil:
		n.greet(l, f)
	case f.Type == frameProof && l.key != nil && !l.proven:
		signed := transcript(l.peerRole(), l.key, n.publicKey(), l.peerNonce, l.nonce)
		if !ed25519.Verify(l.key, signed, f.Sig) {
			n.reject(l, "無法確認對方的身分")
			return
		}
		l.proven = true
		if l.role == roleHost {
			n.welcome(l)
		} else {
			n.enter(l)
		}
	case !l.proven:
		n.reject(l, "對方沒有先確認身分")
	case l.role == roleHost:
		n.fromGuest(l, f)
	case n.remote != nil && n.remote.link == l:
		n.fromHost(l, f)
	}
}

// 以下方法需持有 n.mu。

// greet 檢查對方的 hello，並證明自己的身分。
func (n *Node) greet(l *link, f frame) {
	switch {
	case f.Role != l.peerRole():
		// 同一個邀請碼的隊員之間也會連上，彼此沒有事情要做。
		n.drop(l)
		return
	case f.Version != n.cfg.Version:
		n.reject(l, "和隊長的遊戲版本不同，請雙方重新整理網頁後再試")
		return
	case len(f.Key) != ed25519.PublicKeySize || len(f.Nonce) != nonceSize:
		n.reject(l, "收到無法辨識的訊息")
		return
	case bytes.Equal(f.Key, n.publicKey()):
		n.reject(l, "隊長使用和你相同的存檔，不能加入")
		return
	}
	l.key, l.peerNonce = f.Key, f.Nonce
	signed := transcript(l.role, n.publicKey(), l.key, l.nonce, l.peerNonce)
	n.sendFrame(l, frame{Type: frameProof, Sig: ed25519.Sign(n.cfg.Key, signed)})
}

// reject 中斷不能使用的連線；自己正要加入隊伍時告訴頁面原因。
func (n *Node) reject(l *link, message string) {
	slog.Warn("中斷與其他玩家的連線", "role", l.role, "reason", message)
	n.drop(l)
	if l.role == roleGuest && n.remote != nil && (n.remote.link == nil || n.remote.link == l) {
		n.joinFailed(message)
	}
}

// drop 中斷一條連線，不通知對方原因。
func (n *Node) drop(l *link) {
	delete(n.links, l.id)
	n.cfg.Network.Close(l.id)
	if l.guest != nil {
		n.dropGuest(l.guest)
	}
}

func (n *Node) publicKey() []byte { return n.cfg.Key.Public().(ed25519.PublicKey) }

func (n *Node) sendFrame(l *link, f frame) { n.cfg.Network.Send(l.id, encode(f)) }

// sendGame 轉送一則閘道的訊息。data 已是 JSON，直接包在外層裡，避免重新編碼每一則戰鬥訊息。
func (n *Node) sendGame(l *link, data []byte) { n.cfg.Network.Send(l.id, wrapGame(data)) }

func wrapGame(data []byte) []byte {
	const head, tail = `{"t":"` + frameGame + `","d":`, `}`
	out := make([]byte, 0, len(head)+len(data)+len(tail))
	return append(append(append(out, head...), data...), tail...)
}

// 隊長可以請隊員執行的事。
const callCharacter = "character" // 回傳 account.Character

// answer 在隊員的瀏覽器執行隊長的請求並回覆。
func (n *Node) answer(l *link, f frame) {
	reply := frame{Type: frameReply, ID: f.ID}
	result, err := n.perform(n.ctx, f)
	if err == nil {
		reply.Data, err = json.Marshal(result)
	}
	if err != nil {
		slog.Error("執行隊長的請求失敗", "method", f.Method, "error", err)
		reply.Error = err.Error()
	}
	n.sendFrame(l, reply)
}

func (n *Node) perform(ctx context.Context, f frame) (any, error) {
	switch f.Method {
	case callCharacter:
		sheet, err := n.cfg.Characters.Get(ctx, n.cfg.Self.Account.ID)
		if errors.Is(err, account.ErrNoCharacter) {
			return nil, account.ErrNoCharacter
		}
		return sheet.Character, err
	default:
		return nil, fmt.Errorf("不支援 %q", f.Method)
	}
}
