package peer

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/party"
)

// MaxFriends 是好友碼的數量上限（WEB-08）。每位好友都要維持一條配對與連線，所以比伺服器版少。
const MaxFriends = 20

// StatusUnknown 表示中繼站無法使用，不知道好友是否在線。
const StatusUnknown account.Presence = "unknown"

const (
	// friendInterval 是檢查自己的狀態是否改變、需要告訴好友的間隔。
	friendInterval = time.Second
	// maxFriendFrame 是好友之間單則訊息的位元組上限。
	maxFriendFrame = 4 << 10
	// maxFriendLinks 是同一位好友同時連入的上限，包含還沒確認身分的人。
	maxFriendLinks = 4
	// roleFriend 是好友之間簽署身分時的角色。
	roleFriend = "friend"
)

// 好友之間的訊息種類；身分確認與隊伍連線共用 hello 與 proof。
const (
	frameProfile = "profile" // 自己的角色與狀態
	frameInvite  = "invite"  // 邀請加入隊伍
)

var (
	// ErrBadFriendCode 表示好友碼的格式不正確。
	ErrBadFriendCode = errors.New("好友碼不正確，請確認有完整複製")
	// ErrAlreadyAdded 表示已加過好友碼，對方還沒加自己。
	ErrAlreadyAdded = errors.New("已經加過這個好友碼，等待對方也加入你的好友碼")
	// ErrUnknownFriend 表示名單中沒有這個好友碼。
	ErrUnknownFriend = errors.New("名單中沒有這個好友碼")
	// ErrFriendsFull 表示名單已滿。
	ErrFriendsFull = fmt.Errorf("最多只能加 %d 個好友碼", MaxFriends)
)

// FriendNetwork 是頁面提供的好友連線。方法不可阻塞，也不可在返回前回頭呼叫 Node。
type FriendNetwork interface {
	// Rooms 設定要停留的所有配對房間，連上的對方以 Node.FriendOpened 通知。
	Rooms(rooms []string)
	Send(link int, data []byte)
	Close(link int)
}

// FriendStore 保存好友名單。
type FriendStore interface {
	Friends(ctx context.Context) ([]Friend, error)
	SaveFriends(ctx context.Context, friends []Friend) error
}

// Friend 是存檔中的一位好友；角色資料是最後一次連線時的內容。
type Friend struct {
	Key ed25519.PublicKey `json:"key"`
	// Mutual 表示曾經連上，也就是對方也加了自己。
	Mutual   bool   `json:"mutual"`
	Name     string `json:"name,omitempty"`
	Level    int    `json:"level,omitempty"`
	WeaponID string `json:"weapon_id,omitempty"`
}

// FriendView 是好友清單的一列。
type FriendView struct {
	Friend
	Code   string
	Status account.Presence // 只有 Mutual 時有意義
}

// friendProfile 是好友之間交換的角色與狀態。
type friendProfile struct {
	Name     string           `json:"name"`
	Level    int              `json:"level"`
	WeaponID string           `json:"weapon_id"`
	Status   account.Presence `json:"status"`
}

type friendInvitation struct {
	Name  string `json:"name,omitempty"` // 只在交給頁面時使用
	Code  string `json:"code"`
	Floor int    `json:"floor"`
}

type friendInvited struct {
	Name    string `json:"name"`
	Created bool   `json:"created,omitempty"`
}

// friendLink 是與好友的一條連線。
type friendLink struct {
	id        int
	room      string
	key       ed25519.PublicKey // 這個房間應該出現的人
	nonce     []byte
	peerNonce []byte
	proven    bool
	// sent 是最後送給對方的內容，profile 是對方最後送來的內容；沒有時為零值。
	sent, profile friendProfile
}

var friendEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// FriendCode 是公鑰的文字形式。
func FriendCode(key ed25519.PublicKey) string { return friendEncoding.EncodeToString(key) }

// parseFriendCode 解析玩家輸入的好友碼，不分大小寫並忽略空白。
func parseFriendCode(input string) (ed25519.PublicKey, bool) {
	key, err := friendEncoding.DecodeString(strings.ToUpper(strings.Join(strings.Fields(input), "")))
	return key, err == nil && len(key) == ed25519.PublicKeySize
}

// friendRoom 是兩人專用的配對房間；雙方算出相同的名稱。
func friendRoom(a, b ed25519.PublicKey) string {
	if bytes.Compare(a, b) > 0 {
		a, b = b, a
	}
	sum := sha256.Sum256(slices.Concat([]byte("swordspire friend v1"), a, b))
	return friendEncoding.EncodeToString(sum[:])
}

// friendLabel 是顯示給玩家的名稱；角色名稱可能重複，附上好友碼的末 4 碼。
func friendLabel(f *Friend) string {
	code := FriendCode(f.Key)
	return fmt.Sprintf("%s（%s）", f.Name, code[len(code)-4:])
}

// LoadFriends 讀取好友名單並開始更新狀態，在 Connect 之前呼叫一次。
func (n *Node) LoadFriends(ctx context.Context) error {
	friends, err := n.cfg.FriendStore.Friends(ctx)
	if err != nil {
		return fmt.Errorf("讀取好友: %w", err)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, f := range friends {
		if len(f.Key) == ed25519.PublicKeySize && len(n.friends) < MaxFriends && n.friend(f.Key) == nil && !bytes.Equal(f.Key, n.publicKey()) {
			n.friends = append(n.friends, &f)
		}
	}
	go n.announce()
	return nil
}

// Code 是自己的好友碼。
func (n *Node) Code() string { return FriendCode(n.publicKey()) }

// Friends 列出好友名單，依加入順序。
func (n *Node) Friends() []FriendView {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []FriendView
	for _, f := range n.friends {
		out = append(out, FriendView{Friend: *f, Code: FriendCode(f.Key), Status: n.presence(f)})
	}
	return out
}

// AddFriend 把好友碼加入名單；對方也加入自己後才成為好友。
func (n *Node) AddFriend(ctx context.Context, code string) error {
	key, ok := parseFriendCode(code)
	if !ok {
		return ErrBadFriendCode
	}
	n.mu.Lock()
	known := n.friend(key)
	var err error
	switch {
	case bytes.Equal(key, n.publicKey()):
		err = account.ErrFriendSelf
	case known != nil && known.Mutual:
		err = account.ErrAlreadyFriends
	case known != nil:
		err = ErrAlreadyAdded
	case len(n.friends) >= MaxFriends:
		err = ErrFriendsFull
	default:
		n.friends = append(n.friends, &Friend{Key: key})
		n.watchFriends()
	}
	n.mu.Unlock()
	if err != nil {
		return err
	}
	return n.saveFriends(ctx)
}

// RemoveFriend 從名單移除好友碼；對方的名單不變，之後看到的狀態是離線。
func (n *Node) RemoveFriend(ctx context.Context, code string) error {
	key, _ := parseFriendCode(code)
	n.mu.Lock()
	f := n.friend(key)
	if f == nil {
		n.mu.Unlock()
		return ErrUnknownFriend
	}
	n.friends = slices.DeleteFunc(n.friends, func(other *Friend) bool { return other == f })
	for _, l := range n.friendLinks {
		if l.key.Equal(f.Key) {
			l.proven = false // 頁面會收到更新後的清單，不必再通知
			n.dropFriend(l)
		}
	}
	n.watchFriends()
	n.mu.Unlock()
	return n.saveFriends(ctx)
}

// saveFriends 寫入目前的名單。寫入要等瀏覽器，不可在持有 n.mu 時呼叫。
func (n *Node) saveFriends(ctx context.Context) error {
	n.savingFriends.Lock()
	defer n.savingFriends.Unlock()
	n.mu.Lock()
	friends := make([]Friend, 0, len(n.friends))
	for _, f := range n.friends {
		friends = append(friends, *f)
	}
	n.mu.Unlock()
	if err := n.cfg.FriendStore.SaveFriends(ctx, friends); err != nil {
		return fmt.Errorf("保存好友: %w", err)
	}
	return nil
}

// SetRelays 在中繼站可用與否改變時由頁面呼叫。
func (n *Node) SetRelays(online bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.relays != online {
		n.relays = online
		n.friendsChanged()
	}
}

// FriendOpened 在 room 連上一個瀏覽器時呼叫。
func (n *Node) FriendOpened(id int, room string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	i := slices.IndexFunc(n.friends, func(f *Friend) bool { return friendRoom(f.Key, n.publicKey()) == room })
	same := 0
	for _, l := range n.friendLinks {
		if l.room == room {
			same++
		}
	}
	if i < 0 || same >= maxFriendLinks {
		n.cfg.FriendNetwork.Close(id)
		return
	}
	l := &friendLink{id: id, room: room, key: n.friends[i].Key, nonce: make([]byte, nonceSize)}
	_, _ = rand.Read(l.nonce) // 依文件不會回傳錯誤
	n.friendLinks[id] = l
	n.sendFriend(l, frame{Type: frameHello, Key: n.publicKey(), Nonce: l.nonce})
}

// FriendClosed 在與好友的連線中斷時呼叫。
func (n *Node) FriendClosed(id int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if l := n.friendLinks[id]; l != nil {
		delete(n.friendLinks, id)
		if l.proven {
			n.friendsChanged()
		}
	}
}

// FriendText 處理好友送來的一則訊息，不會阻塞。
func (n *Node) FriendText(id int, data []byte) {
	n.mu.Lock()
	defer n.mu.Unlock()
	l := n.friendLinks[id]
	if l == nil {
		return
	}
	var f frame
	if len(data) > maxFriendFrame || json.Unmarshal(data, &f) != nil {
		n.dropFriend(l)
		return
	}
	switch {
	case f.Type == frameHello && l.peerNonce == nil:
		// 房間名稱可由雙方公開的好友碼算出，其他人也能進來。
		if !l.key.Equal(ed25519.PublicKey(f.Key)) || len(f.Nonce) != nonceSize {
			n.dropFriend(l)
			return
		}
		l.peerNonce = f.Nonce
		signed := transcript(roleFriend, n.publicKey(), l.key, l.nonce, l.peerNonce)
		n.sendFriend(l, frame{Type: frameProof, Sig: ed25519.Sign(n.cfg.Key, signed)})
	case f.Type == frameProof && l.peerNonce != nil && !l.proven:
		if !ed25519.Verify(l.key, transcript(roleFriend, l.key, n.publicKey(), l.peerNonce, l.nonce), f.Sig) {
			n.dropFriend(l)
			return
		}
		l.proven = true // 角色與狀態由 announce 送出
	case !l.proven:
		n.dropFriend(l)
	case f.Type == frameProfile:
		n.friendProfile(l, f.Data)
	case f.Type == frameInvite:
		n.friendInvite(l, f.Data)
	}
}

// announce 把自己的角色與狀態告訴連線中的好友，之後有改變時再送。
func (n *Node) announce() {
	ticker := time.NewTicker(friendInterval)
	defer ticker.Stop()
	for {
		select {
		case <-n.ctx.Done():
			return
		case <-ticker.C:
		}
		n.mu.Lock()
		online := false
		for _, l := range n.friendLinks {
			online = online || l.proven
		}
		n.mu.Unlock()
		if !online {
			continue
		}
		sheet, err := n.cfg.Characters.Get(n.ctx, n.cfg.Self.Account.ID)
		if err != nil {
			continue // 還沒有角色
		}
		n.mu.Lock()
		n.profile = friendProfile{Name: sheet.Name, Level: sheet.Level, WeaponID: sheet.WeaponID, Status: n.status()}
		for _, l := range n.friendLinks {
			if l.proven && l.sent != n.profile {
				l.sent = n.profile
				n.sendFriend(l, frame{Type: frameProfile, Data: encode(n.profile)})
			}
		}
		n.mu.Unlock()
	}
}

// 以下方法需持有 n.mu。

func (n *Node) friend(key ed25519.PublicKey) *Friend {
	for _, f := range n.friends {
		if f.Key.Equal(key) {
			return f
		}
	}
	return nil
}

// watchFriends 請頁面停留在每位好友的房間。
func (n *Node) watchFriends() {
	rooms := make([]string, 0, len(n.friends))
	for _, f := range n.friends {
		rooms = append(rooms, friendRoom(f.Key, n.publicKey()))
	}
	n.cfg.FriendNetwork.Rooms(rooms)
}

func (n *Node) sendFriend(l *friendLink, f frame) { n.cfg.FriendNetwork.Send(l.id, encode(f)) }

func (n *Node) dropFriend(l *friendLink) {
	delete(n.friendLinks, l.id)
	n.cfg.FriendNetwork.Close(l.id)
	if l.proven {
		n.friendsChanged()
	}
}

// friendsChanged 請頁面重新讀取好友清單。
func (n *Node) friendsChanged() {
	n.toUI(encode(response{Type: typeFriendChanged, Data: struct{}{}}))
}

// status 是自己目前的狀態。
func (n *Node) status() account.Presence {
	switch {
	case n.remote != nil && n.remote.run, n.gateway.InRun(n.cfg.Self.Account.ID):
		return account.PresenceRun
	case n.remote != nil, n.code != "":
		return account.PresenceParty
	default:
		return account.PresenceTown
	}
}

// onlineLink 回傳與好友的連線，沒有時為 nil。對方重新整理後，舊連線可能還沒被發現中斷，取最新的。
func (n *Node) onlineLink(f *Friend) *friendLink {
	var latest *friendLink
	for _, l := range n.friendLinks {
		if l.key.Equal(f.Key) && l.profile.Status != "" && (latest == nil || l.id > latest.id) {
			latest = l
		}
	}
	return latest
}

func (n *Node) presence(f *Friend) account.Presence {
	if l := n.onlineLink(f); l != nil {
		return l.profile.Status
	}
	if !n.relays {
		return StatusUnknown
	}
	return account.PresenceOffline
}

// friendProfile 更新好友的角色與狀態；內容不正確時忽略。
func (n *Node) friendProfile(l *friendLink, data []byte) {
	var p friendProfile
	f := n.friend(l.key)
	if f == nil || json.Unmarshal(data, &p) != nil || p == l.profile {
		return
	}
	known := []account.Presence{account.PresenceTown, account.PresenceParty, account.PresenceRun}
	if !slices.Contains(known, p.Status) || n.cfg.Characters.CheckProfile(p.Name, p.Level, p.WeaponID) != nil {
		slog.Warn("好友的資料不正確", "friend", FriendCode(l.key))
		return
	}
	l.profile = p
	next := Friend{Key: f.Key, Mutual: true, Name: p.Name, Level: p.Level, WeaponID: p.WeaponID}
	if next.Name != f.Name || next.Level != f.Level || next.WeaponID != f.WeaponID || !f.Mutual {
		*f = next
		go func() {
			if err := n.saveFriends(n.ctx); err != nil {
				slog.Error("保存好友資料失敗", "error", err)
			}
		}()
	}
	n.friendsChanged()
}

// friendInvite 把好友的組隊邀請交給頁面；自己不在城鎮時忽略。
func (n *Node) friendInvite(l *friendLink, data []byte) {
	var in friendInvitation
	f := n.friend(l.key)
	if f == nil || !f.Mutual || n.status() != account.PresenceTown || json.Unmarshal(data, &in) != nil {
		return
	}
	code, ok := party.ParseCode(in.Code)
	if !ok {
		return
	}
	n.toUI(encode(response{Type: typeFriendInvitation, Data: friendInvitation{Name: friendLabel(f), Code: code, Floor: in.Floor}}))
}

// inviteFriend 邀請好友加入自己所在的隊伍（PTY-18）；沒有隊伍時先建立一支（PTY-19）。
func (n *Node) inviteFriend(req request) {
	var data struct {
		Name string `json:"name"` // 靜態版以好友碼指定
	}
	_ = json.Unmarshal(req.Data, &data) // 格式錯誤時好友碼是空的
	key, _ := parseFriendCode(data.Name)
	f := n.friend(key)
	switch {
	case f == nil || !f.Mutual:
		n.fail(req.Seq, "not_friends", account.ErrNotFriends.Error())
	case n.presence(f) != account.PresenceTown:
		n.fail(req.Seq, "friend_busy", "好友不在城鎮")
	case n.status() == account.PresenceRun:
		n.fail(req.Seq, "battle_in_progress", party.ErrInBattle.Error())
	case n.party != nil && len(n.party.Members) >= party.MaxMembers:
		n.fail(req.Seq, "party_full", party.ErrFull.Error())
	case n.party != nil:
		n.sendInvite(f, false)
	case n.remote != nil || n.inviting != nil:
		n.fail(req.Seq, "in_party", "正在加入或建立隊伍，請稍候")
	default:
		n.inviting = &inviting{friend: f, seq: req.Seq}
		n.inject(typePartyCreate, map[string]any{"public": false, "name": n.profile.Name + "的隊伍"})
	}
}

// inviting 是等待隊伍建立完成的好友邀請。
type inviting struct {
	friend *Friend
	seq    int64
}

// invitePending 在為了邀請而建立的隊伍完成後送出邀請，起始關選解鎖的最高起始關。
func (n *Node) invitePending() {
	pending := n.inviting
	if pending == nil {
		return
	}
	n.inviting = nil
	if highest := slices.Max(append([]int{n.party.Floor}, n.party.Floors...)); highest != n.party.Floor {
		n.party.Floor = highest
		n.inject(typePartyFloor, map[string]int{"floor": highest})
	}
	n.sendInvite(pending.friend, true)
}

func (n *Node) sendInvite(f *Friend, created bool) {
	l := n.onlineLink(f)
	if l == nil {
		n.fail(0, "friend_offline", party.ErrOffline.Error())
		return
	}
	n.sendFriend(l, frame{Type: frameInvite, Data: encode(friendInvitation{Code: n.party.Code, Floor: n.party.Floor})})
	n.toUI(encode(response{Type: typeFriendInvited, Data: friendInvited{Name: friendLabel(f), Created: created}}))
}
