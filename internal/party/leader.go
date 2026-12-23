package party

import (
	"slices"
	"sync"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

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
	if target.offline || s.fixed {
		return ErrNoMember
	}
	t.leader = target
	s.broadcast(t, "")
	return nil
}

// Handover 是把隊伍交給另一台主機時需要的內容。
type Handover struct {
	AccountID int64 // 新隊長
	Info      Info
	Floor     int
}

// Handover 確認帳號可以在城鎮把隊長交給 memberID，並回傳重建隊伍需要的內容；不改變隊伍。
func (s *Service) Handover(accountID int64, memberID string) (Handover, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.clients[accountID]
	if c == nil {
		return Handover{}, ErrStale
	}
	t, target, err := s.leaderTarget(c, memberID)
	switch {
	case err != nil:
		return Handover{}, err
	case t.battle:
		return Handover{}, ErrInBattle
	case target.offline:
		return Handover{}, ErrNoMember
	}
	return Handover{
		AccountID: target.client.account, Info: Info{Name: t.name, Description: t.desc}, Floor: t.floor,
	}, nil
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
