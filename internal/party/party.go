// Package party 管理組隊：建立與加入隊伍、公開列表、準備與隊長操作。
//
// 隊伍只存在記憶體中，戰鬥中斷線的成員保留位置供同帳號的新連線接回。所有操作由 Service 依序執行，成員透過 Client 收到一致順序的隊伍狀態與聊天訊息。
package party

import (
	"cmp"
	"crypto/rand"
	"errors"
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

// Profile 是加入隊伍時帶入的角色資料，回城時由 Service.Refresh 更新。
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
	// ReasonDisbanded 表示固定的隊長離開，隊伍解散（見 Service.FixLeader）。
	ReasonDisbanded Reason = "disbanded"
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
	// fixed 為 true 時隊長不會換人，見 FixLeader。
	fixed bool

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

// FixLeader 讓建立者始終是隊長，用於隊長就是主機的靜態網頁版（WEB-06）：隊長斷線時不轉移，
// 在城鎮離開時隊伍解散，戰鬥中不能離開。需在開始使用 Service 前呼叫。
func (s *Service) FixLeader() { s.fixed = true }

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

// ParseCode 整理玩家輸入的邀請碼（不分大小寫、去掉前後空白），並回報格式是否正確。
func ParseCode(input string) (code string, ok bool) {
	code = strings.ToUpper(strings.TrimSpace(input))
	return code, len(code) == CodeLength && strings.Trim(code, codeAlphabet) == ""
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
			if t.leader.offline && !s.fixed {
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
	t, m, err := s.find(c)
	if err != nil {
		return err
	}
	if s.fixed && t.battle && t.leader == m {
		return ErrInBattle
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
