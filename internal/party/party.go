// Package party 管理組隊：建立與加入隊伍、公開列表、準備與隊長操作。
//
// 隊伍只存在記憶體中，戰鬥中斷線的成員保留位置供同帳號的新連線接回。所有操作由 Service 依序執行，成員透過 Client 收到一致順序的隊伍狀態與聊天訊息。
package party

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

const (
	// MaxMembers 是隊伍人數上限。
	MaxMembers = 6
	// CodeLength 是邀請碼長度。
	CodeLength = 6
	// codeAlphabet 不含容易混淆的 0、O、1、I；長度 32 能整除 256，抽字不偏。
	codeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	// firstFloor 是不需解鎖的起始關。
	firstFloor = 1
	// listLimit 是公開列表一次最多回傳的隊伍數。
	listLimit = 50
	// clientBuffer 是客戶端可累積未讀的訊息數，超過即視為過慢。
	clientBuffer = 64
	// MaxNameRunes 與 MaxDescriptionRunes 是隊伍名稱與簡介的字數上限。
	MaxNameRunes        = 20
	MaxDescriptionRunes = 60
)

var (
	// ErrInParty 表示已經在隊伍中。
	ErrInParty = errors.New("你已經在隊伍中")
	// ErrNotInParty 表示不在任何隊伍中。
	ErrNotInParty = errors.New("你不在隊伍中")
	// ErrNotFound 表示沒有這個邀請碼的隊伍。
	ErrNotFound = errors.New("找不到這個隊伍")
	// ErrFull 表示隊伍已滿。
	ErrFull = errors.New("隊伍人數已滿")
	// ErrKicked 表示曾被這個隊伍踢出。
	ErrKicked = errors.New("你已被移出這個隊伍")
	// ErrNotLeader 表示只有隊長能執行。
	ErrNotLeader = errors.New("只有隊長能執行這個操作")
	// ErrMemberOffline 表示有成員斷線中，不能出發。
	ErrMemberOffline = errors.New("有成員離線中")
	// ErrBadInfo 表示隊伍名稱或簡介不合規定。
	ErrBadInfo = errors.New("隊伍名稱或簡介不合規定")
	// ErrEventClosed 表示隊伍選了限時活動挑戰，但活動目前沒有開放。
	ErrEventClosed = errors.New("限時活動目前沒有開放")
	// ErrFloorLocked 表示有成員尚未解鎖該起始關。
	ErrFloorLocked = errors.New("這個起始關尚未解鎖")
	// ErrNoMember 表示隊伍中沒有可操作的該成員。
	ErrNoMember = errors.New("隊伍中沒有這位成員")
	// ErrInBattle 表示隊伍正在戰鬥中。
	ErrInBattle = errors.New("隊伍正在戰鬥中")
	// ErrNotInBattle 表示隊伍沒有在爬塔。
	ErrNotInBattle = errors.New("隊伍沒有在爬塔")
	// ErrNoAttacker 表示出發時沒有任何成員使用自動戰鬥。
	ErrNoAttacker = errors.New("至少要有一人使用自動戰鬥")
	// ErrOffline 表示邀請的對象沒有連線。
	ErrOffline = errors.New("好友目前離線")
	// ErrBusy 表示邀請的對象已在隊伍中。
	ErrBusy = errors.New("好友組隊中或爬塔中")
	// ErrTargetKicked 表示邀請的對象曾被移出這個隊伍。
	ErrTargetKicked = errors.New("這位好友已被移出這個隊伍")
	// ErrBadMode 表示沒有這種戰鬥模式。
	ErrBadMode = errors.New("未知的戰鬥模式")
	// ErrStale 表示這個 Client 已中斷或被同帳號的新連線取代。
	ErrStale = errors.New("連線已失效")
)

// Profile 是加入隊伍時帶入的角色資料。
type Profile struct {
	Name   string
	Level  int
	Weapon string // 武器名稱
	// Floors 是第 1 層以外已解鎖的起始關。
	Floors []int
}

// Reason 說明隊伍狀態為什麼改變，供客戶端提示；一般變更為空。
type Reason string

const (
	ReasonLeft     Reason = "left"     // 自己離開
	ReasonKicked   Reason = "kicked"   // 被隊長移出
	ReasonDeparted Reason = "departed" // 隊長出發
	ReasonReturned Reason = "returned" // 戰鬥結束，回到城鎮
)

// State 是送給一個連線的一則訊息：隊伍狀態；Chat 非 nil、Invitation 非 nil 或
// FriendsChanged 為 true 時則是聊天、組隊邀請或好友清單變動通知。
type State struct {
	Party  *Party `json:"party"` // null 代表不在隊伍中
	Reason Reason `json:"reason,omitempty"`
	// Chat 非 nil 時其他欄位沒有意義。與隊伍狀態共用 channel 以維持先後順序。
	Chat *Chat `json:"-"`
	// Invitation、FriendsChanged 與 Invited 同樣是獨立的訊息，其他欄位沒有意義。
	Invitation     *Invitation `json:"-"`
	FriendsChanged bool        `json:"-"`
	Invited        string      `json:"-"` // 建立隊伍時一併邀請成功的好友名稱
}

// Info 是隊長替隊伍寫的名稱與簡介，讓找隊伍的人知道這隊要做什麼。名稱留空時用「隊長名的隊伍」。
type Info struct {
	Name        string
	Description string
}

// Party 是隊伍目前的內容。
type Party struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Public      bool   `json:"public"`
	Floor       int    `json:"floor"`  // 起始關（全塔序號）
	Floors      []int  `json:"floors"` // 全員都解鎖、可選的起始關
	You         string `json:"you"`    // 收到訊息的成員 ID
	// InBattle 表示隊伍正在戰鬥中，期間只能轉移隊長與離開。
	InBattle bool `json:"in_battle"`
	// Members 依加入順序排列。
	Members []Member `json:"members"`
}

// Member 是隊伍成員。ID 只在隊伍內有意義。
type Member struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Level  int         `json:"level"`
	Weapon string      `json:"weapon"`
	Mode   combat.Mode `json:"mode"` // 出發時使用的戰鬥模式
	Leader bool        `json:"leader"`
	// Offline 表示成員斷線中，位置保留到重連時限為止。
	Offline bool `json:"offline"`
}

// Summary 是公開列表中的一個隊伍。
type Summary struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Floor       int    `json:"floor"`
	Leader      string `json:"leader"`
	Members     int    `json:"members"`
	Max         int    `json:"max"`
}

// Client 是一條連線在組隊系統中的身分。
type Client struct {
	account int64
	ch      chan State // 建立後不再改指向
	closed  bool       // 由 Service.mu 保護
}

// States 依序回傳這位玩家的隊伍狀態與聊天訊息。中斷連線或跟不上進度時 channel 會關閉。
func (c *Client) States() <-chan State { return c.ch }

// Service 管理所有隊伍，可由多個 goroutine 同時使用。
type Service struct {
	eventOpen func() bool // nil 代表沒有限時活動

	newCode func() string

	mu sync.Mutex // 保護以下欄位與所有隊伍
	// clients 是每個帳號目前有效的連線。
	clients map[int64]*Client
	teams   map[string]*team // 邀請碼 → 隊伍
	joined  map[int64]*team  // 帳號 → 所在隊伍
	created int              // 建立過的隊伍數，用於列表排序
}

type team struct {
	order   int
	code    string
	name    string
	desc    string
	public  bool
	floor   int
	leader  *member
	members []*member // 依加入順序
	kicked  map[int64]bool
	nextID  int
	battle  bool          // 出發後到戰鬥結束前
	version int           // 每次廣播遞增
	said    int           // 聊天訊息數
	chat    []ChatMessage // 近期聊天訊息，由舊到新
}

type member struct {
	id      string
	client  *Client
	profile Profile
	mode    combat.Mode
	offline bool // 斷線中，不可再傳送給 client
}

// OfferEvent 讓隊伍在 open 回報 true 時可以把限時活動挑戰（content.EventFloor）選為目的地。
// 需在開始使用 Service 前呼叫。
func (s *Service) OfferEvent(open func() bool) { s.eventOpen = open }

// floors 是隊伍可選的目的地：開放中的活動挑戰，以及全員都解鎖的起始關。
func (s *Service) floors(t *team) []int {
	if s.eventOpen != nil && s.eventOpen() {
		return append([]int{content.EventFloor}, t.floors()...)
	}
	return t.floors()
}

// NewService 建立 Service。newCode 產生邀請碼，nil 時使用隨機邀請碼。
func NewService(newCode func() string) *Service {
	if newCode == nil {
		newCode = randomCode
	}
	return &Service{
		newCode: newCode,
		clients: map[int64]*Client{},
		teams:   map[string]*team{},
		joined:  map[int64]*team{},
	}
}

func randomCode() string {
	b := make([]byte, CodeLength)
	_, _ = rand.Read(b) // 依文件不會回傳錯誤
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b)
}

// Connect 讓新連線成為帳號的有效身分，原本的身分失效。隊伍戰鬥中或位置保留中時
// 由新連線接手原本的位置，否則離開原本的隊伍。
func (s *Service) Connect(accountID int64) *Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := &Client{account: accountID, ch: make(chan State, clientBuffer)}
	if t := s.joined[accountID]; t != nil {
		if m := t.member(accountID); t.battle || m.offline {
			s.clients[accountID] = c
			m.client, m.offline = c, false
			if t.leader.offline {
				t.leader = m
			}
			s.broadcast(t, "")
			s.sendHistory(t, c)
			return c
		}
		s.remove(accountID, "")
	}
	s.clients[accountID] = c
	return c
}

// Disconnect 在連線中斷時呼叫並關閉 c 的 channel。隊伍戰鬥中保留位置，否則離開隊伍；
// 隊長斷線時身分轉移給在線成員。
func (s *Service) Disconnect(c *Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 被取代或跟不上的 Client 已不在 clients 中，channel 仍需關閉。
	closeClient(c)
	if s.clients[c.account] == c {
		delete(s.clients, c.account)
		s.drop(c.account)
	}
}

// Quit 在登出時呼叫：離開隊伍、不保留位置，並關閉 c 的 channel。
func (s *Service) Quit(c *Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	closeClient(c)
	if s.clients[c.account] == c {
		delete(s.clients, c.account)
		s.remove(c.account, "")
	}
}

// Expire 移除斷線帳號保留中的位置；帳號在線或不在隊伍中時無作用。
func (s *Service) Expire(accountID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.joined[accountID]; t != nil && t.member(accountID).offline {
		s.remove(accountID, "")
	}
}

// Create 建立隊伍，建立者是隊長；名稱用預設值、沒有簡介。
func (s *Service) Create(c *Client, p Profile, public bool) error {
	return s.CreateWithInfo(c, p, public, Info{})
}

// CreateWithInfo 建立有名稱與簡介的隊伍，建立者是隊長。名稱與簡介不合規定時回傳 ErrBadInfo。
func (s *Service) CreateWithInfo(c *Client, p Profile, public bool, info Info) error {
	info, err := cleanInfo(info, p.Name)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.canEnter(c); err != nil {
		return err
	}
	t := s.newTeam(public, firstFloor)
	t.name, t.desc = info.Name, info.Description
	s.add(t, c, p)
	return nil
}

// cleanInfo 去掉前後空白並檢查長度與控制字元；名稱留空時補預設值。
func cleanInfo(info Info, leader string) (Info, error) {
	info.Name = strings.TrimSpace(info.Name)
	info.Description = strings.TrimSpace(info.Description)
	if info.Name == "" {
		info.Name = leader + "的隊伍"
	}
	if utf8.RuneCountInString(info.Name) > MaxNameRunes || utf8.RuneCountInString(info.Description) > MaxDescriptionRunes {
		return Info{}, ErrBadInfo
	}
	for _, r := range info.Name + info.Description {
		if unicode.IsControl(r) {
			return Info{}, ErrBadInfo
		}
	}
	return info, nil
}

// Join 用邀請碼加入隊伍；邀請碼不分大小寫。
func (s *Service) Join(c *Client, p Profile, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.canEnter(c); err != nil {
		return err
	}
	t := s.teams[strings.ToUpper(strings.TrimSpace(code))]
	switch {
	case t == nil:
		return ErrNotFound
	case t.kicked[c.account]:
		return ErrKicked
	case t.battle:
		return ErrInBattle
	case len(t.members) >= MaxMembers:
		return ErrFull
	case t.floor != content.EventFloor && !unlocked(p, t.floor):
		return ErrFloorLocked
	}
	s.add(t, c, p)
	return nil
}

// Leave 離開目前的隊伍。
func (s *Service) Leave(c *Client) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, _, err := s.find(c); err != nil {
		return err
	}
	s.remove(c.account, ReasonLeft)
	return nil
}

// Joined 回報 c 是否在隊伍中。
func (s *Service) Joined(c *Client) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _, err := s.find(c)
	return err == nil
}

// SetMode 設定自己下次出發使用的戰鬥模式，只能在城鎮更改。
func (s *Service) SetMode(c *Client, mode combat.Mode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if mode != combat.ModeAttack && mode != combat.ModeDefend {
		return ErrBadMode
	}
	t, m, err := s.find(c)
	if err != nil {
		return err
	}
	if t.battle {
		return ErrInBattle
	}
	m.mode = mode
	s.broadcast(t, "")
	return nil
}

// IsLeader 回報 c 是否是所在隊伍的隊長；不在隊伍中時回傳 false。
func (s *Service) IsLeader(c *Client) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, m, err := s.find(c)
	return err == nil && t.leader == m
}

// SetRunMode 在整備點記錄自己改過的戰鬥模式，讓回到城鎮後仍沿用。只在隊伍出發後可用。
func (s *Service) SetRunMode(c *Client, mode combat.Mode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if mode != combat.ModeAttack && mode != combat.ModeDefend {
		return ErrBadMode
	}
	t, m, err := s.find(c)
	if err != nil {
		return err
	}
	if !t.battle {
		return ErrNotInBattle
	}
	m.mode = mode
	s.broadcast(t, "")
	return nil
}

// Kick 由隊長把另一位成員移出隊伍；被移出的帳號不能再加入這個隊伍。
func (s *Service) Kick(c *Client, memberID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, target, err := s.leaderTarget(c, memberID)
	if err != nil {
		return err
	}
	if t.battle {
		return ErrInBattle
	}
	t.kicked[target.client.account] = true
	s.remove(target.client.account, ReasonKicked)
	return nil
}

// Transfer 由隊長把隊長身分交給另一位成員。
func (s *Service) Transfer(c *Client, memberID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, target, err := s.leaderTarget(c, memberID)
	if err != nil {
		return err
	}
	if target.offline {
		return ErrNoMember
	}
	t.leader = target
	s.broadcast(t, "")
	return nil
}

// SetFloor 由隊長選擇起始關。起始關改變時所有人需重新準備。
func (s *Service) SetFloor(c *Client, floor int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, m, err := s.find(c)
	if err != nil {
		return err
	}
	if t.leader != m {
		return ErrNotLeader
	}
	if t.battle {
		return ErrInBattle
	}
	if !slices.Contains(s.floors(t), floor) {
		return ErrFloorLocked
	}
	t.floor = floor
	s.broadcast(t, "")
	return nil
}

// Departure 是一次出發：參戰的成員，以及戰鬥結束時讓隊伍回到城鎮的操作。
type Departure struct {
	Members []Departing // 依加入順序
	Floor   int         // 起始關

	service *Service
	team    *team
	once    sync.Once
}

// Departing 是一位出發的成員。
type Departing struct {
	AccountID int64
	Mode      combat.Mode
}

// Finish 在戰鬥結束時讓隊伍回到城鎮。
func (d *Departure) Finish() { d.end(ReasonReturned) }

// Abort 在戰鬥無法開始時讓隊伍回到城鎮。
func (d *Departure) Abort() { d.end("") }

// end 只有第一次呼叫有作用。
func (d *Departure) end(reason Reason) {
	d.once.Do(func() {
		s := d.service
		s.mu.Lock()
		defer s.mu.Unlock()
		d.team.battle = false
		// 成員全部離開後隊伍已解散。
		if s.teams[d.team.code] == d.team {
			s.broadcast(d.team, reason)
		}
	})
}

// Depart 由隊長在城鎮出發，且至少一人使用自動戰鬥；不需要成員先「準備」。
// 呼叫端需在戰鬥結束時呼叫 Departure 的 Finish 或 Abort。
func (s *Service) Depart(c *Client) (*Departure, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, m, err := s.find(c)
	if err != nil {
		return nil, err
	}
	switch {
	case t.leader != m:
		return nil, ErrNotLeader
	case t.battle:
		return nil, ErrInBattle
	case slices.ContainsFunc(t.members, func(m *member) bool { return m.offline }):
		return nil, ErrMemberOffline
	case !slices.ContainsFunc(t.members, func(m *member) bool { return m.mode == combat.ModeAttack }):
		return nil, ErrNoAttacker
	}
	// 選了活動之後活動可能已經結束。
	if t.floor == content.EventFloor && !slices.Contains(s.floors(t), content.EventFloor) {
		return nil, ErrEventClosed
	}
	d := &Departure{service: s, team: t, Floor: t.floor}
	for _, m := range t.members {
		d.Members = append(d.Members, Departing{AccountID: m.client.account, Mode: m.mode})
	}
	t.battle = true
	s.broadcast(t, ReasonDeparted)
	return d, nil
}

// List 回傳未滿且不在戰鬥中的公開隊伍，依建立順序排列；floor 為 0 時不篩選起始關。
func (s *Service) List(floor int) []Summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found []*team
	for _, t := range s.teams {
		if t.public && !t.battle && len(t.members) < MaxMembers && (floor == 0 || t.floor == floor) {
			found = append(found, t)
		}
	}
	slices.SortFunc(found, func(a, b *team) int { return cmp.Compare(a.order, b.order) })
	out := make([]Summary, 0, min(len(found), listLimit))
	for _, t := range found[:min(len(found), listLimit)] {
		out = append(out, Summary{
			Code: t.code, Name: t.name, Description: t.desc, Floor: t.floor, Leader: t.leader.profile.Name,
			Members: len(t.members), Max: MaxMembers,
		})
	}
	return out
}

// 以下方法需持有 s.mu。

// newTeam 登記一支還沒有成員的隊伍。
func (s *Service) newTeam(public bool, floor int) *team {
	code := s.newCode()
	for s.teams[code] != nil {
		code = s.newCode()
	}
	s.created++
	t := &team{order: s.created, code: code, public: public, floor: floor, kicked: map[int64]bool{}}
	s.teams[code] = t
	return t
}

func (s *Service) canEnter(c *Client) error {
	if s.clients[c.account] != c {
		return ErrStale
	}
	if s.joined[c.account] != nil {
		return ErrInParty
	}
	return nil
}

// find 回傳 c 所在的隊伍與自己的成員資料。
func (s *Service) find(c *Client) (*team, *member, error) {
	if s.clients[c.account] != c {
		return nil, nil, ErrStale
	}
	t := s.joined[c.account]
	if t == nil {
		return nil, nil, ErrNotInParty
	}
	i := slices.IndexFunc(t.members, func(m *member) bool { return m.client == c })
	return t, t.members[i], nil
}

// leaderTarget 確認 c 是隊長，並找出另一位成員。
func (s *Service) leaderTarget(c *Client, memberID string) (*team, *member, error) {
	t, m, err := s.find(c)
	if err != nil {
		return nil, nil, err
	}
	if t.leader != m {
		return nil, nil, ErrNotLeader
	}
	i := slices.IndexFunc(t.members, func(other *member) bool { return other.id == memberID })
	if i < 0 || t.members[i] == m {
		return nil, nil, ErrNoMember
	}
	return t, t.members[i], nil
}

func (s *Service) add(t *team, c *Client, p Profile) {
	t.nextID++
	p.Floors = slices.Clone(p.Floors)
	m := &member{id: fmt.Sprintf("p%d", t.nextID), client: c, profile: p, mode: combat.ModeAttack}
	t.members = append(t.members, m)
	if t.leader == nil {
		t.leader = m
	}
	s.joined[c.account] = t
	s.broadcast(t, "")
	s.sendHistory(t, c)
}

// drop 處理帳號失去連線：隊伍戰鬥中保留位置，否則離開隊伍。
func (s *Service) drop(accountID int64) {
	t := s.joined[accountID]
	if t == nil {
		return
	}
	if !t.battle {
		s.remove(accountID, "")
		return
	}
	m := t.member(accountID)
	m.offline = true
	if t.leader == m {
		t.leader = t.successor()
	}
	s.broadcast(t, "")
}

// remove 讓帳號離開隊伍；reason 非空時通知在線的本人。隊長離開時由接任者遞補。
func (s *Service) remove(accountID int64, reason Reason) {
	t := s.joined[accountID]
	if t == nil {
		return
	}
	delete(s.joined, accountID)
	i := slices.IndexFunc(t.members, func(m *member) bool { return m.client.account == accountID })
	gone := t.members[i]
	t.members = slices.Delete(t.members, i, i+1)
	if reason != "" && !gone.offline {
		s.send(gone.client, State{Reason: reason})
	}
	if len(t.members) == 0 {
		delete(s.teams, t.code)
		return
	}
	if t.leader == gone {
		t.leader = t.successor()
	}
	s.broadcast(t, "")
}

// broadcast 把隊伍狀態送給所有在線成員。
func (s *Service) broadcast(t *team, reason Reason) {
	t.version++
	version := t.version
	floors := s.floors(t)
	members := make([]Member, len(t.members))
	for i, m := range t.members {
		members[i] = Member{
			ID: m.id, Name: m.profile.Name, Level: m.profile.Level, Weapon: m.profile.Weapon,
			Mode: m.mode, Leader: m == t.leader, Offline: m.offline,
		}
	}
	// 傳送失敗會改動成員，先複製名單避免走訪中被修改。
	for _, m := range slices.Clone(t.members) {
		// 較早的傳送失敗已廣播更新的狀態時，這份過期的不再送。
		if t.version != version {
			return
		}
		if m.offline {
			continue
		}
		s.send(m.client, State{
			Reason: reason,
			Party: &Party{
				Code: t.code, Name: t.name, Description: t.desc, Public: t.public, Floor: t.floor, Floors: floors,
				You: m.id, InBattle: t.battle, Members: members,
			},
		})
	}
}

// send 不阻塞：跟不上的客戶端視為斷線。
func (s *Service) send(c *Client, state State) {
	select {
	case c.ch <- state:
	default:
		closeClient(c)
		delete(s.clients, c.account)
		s.drop(c.account)
	}
}

// closeClient 關閉 c 的 channel，重複呼叫無作用。
func closeClient(c *Client) {
	if !c.closed {
		c.closed = true
		close(c.ch)
	}
}

// member 回傳帳號在隊伍中的成員資料；帳號需在隊伍中。
func (t *team) member(accountID int64) *member {
	i := slices.IndexFunc(t.members, func(m *member) bool { return m.client.account == accountID })
	return t.members[i]
}

// successor 是接任隊長的成員：最早加入的在線成員，全員斷線時是最早加入的成員。
func (t *team) successor() *member {
	if i := slices.IndexFunc(t.members, func(m *member) bool { return !m.offline }); i >= 0 {
		return t.members[i]
	}
	return t.members[0]
}

// floors 是全員都解鎖的起始關，由小到大。
func (t *team) floors() []int {
	out := []int{firstFloor}
	for _, floor := range t.members[0].profile.Floors {
		if floor != firstFloor && !slices.ContainsFunc(t.members, func(m *member) bool {
			return !unlocked(m.profile, floor)
		}) {
			out = append(out, floor)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func unlocked(p Profile, floor int) bool {
	return floor == firstFloor || slices.Contains(p.Floors, floor)
}
