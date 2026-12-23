package party

import (
	"fmt"
	"slices"

	"github.com/s9891326/swordspire/internal/combat"
)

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

// Refresh 更新帳號在隊伍中的角色資料（等級、武器、已解鎖的起始關），帳號不在隊伍中時無作用。
// 隊伍在城鎮時立即廣播；戰鬥中則等回城時一併廣播。
func (s *Service) Refresh(accountID int64, p Profile) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.joined[accountID]
	if t == nil {
		return
	}
	p.Floors = slices.Clone(p.Floors)
	t.member(accountID).profile = p
	if !slices.Contains(s.floors(t), t.floor) {
		t.floor = firstFloor
	}
	if !t.battle {
		s.broadcast(t, "")
	}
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
	if t.leader == m && !s.fixed {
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
	if t.leader == gone && s.fixed {
		s.disband(t)
		return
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

// disband 讓剩下的成員都離開並移除隊伍。
func (s *Service) disband(t *team) {
	delete(s.teams, t.code)
	rest := t.members
	t.members = nil
	for _, m := range rest {
		delete(s.joined, m.client.account)
	}
	for _, m := range rest {
		if !m.offline {
			s.send(m.client, State{Reason: ReasonDisbanded})
		}
	}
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
