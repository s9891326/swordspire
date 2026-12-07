package party

import "slices"

// Invitation 是好友送來的組隊邀請（PTY-18）。邀請不保存。
type Invitation struct {
	Name  string `json:"name"` // 邀請者的角色名稱
	Code  string `json:"code"`
	Floor int    `json:"floor"`
}

// Invite 把 c 所在隊伍的邀請碼送給 target 帳號。target 需在線且不在任何隊伍中。
// 是否為好友、是否爬塔中由呼叫端判定。
func (s *Service) Invite(c *Client, target int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, m, err := s.find(c)
	if err != nil {
		return err
	}
	to := s.clients[target]
	switch {
	case t.battle:
		return ErrInBattle
	case len(t.members) >= MaxMembers:
		return ErrFull
	case to == nil:
		return ErrOffline
	case s.joined[target] != nil:
		return ErrBusy
	case t.kicked[target]:
		return ErrTargetKicked
	}
	s.sendInvitation(t, m, to)
	return nil
}

// CreateAndInvite 讓不在隊伍中的 c 建立非公開隊伍並邀請 target 帳號（PTY-19）；
// 起始關是 p 解鎖的最高起始關。target 不在線或已在隊伍中時不建立隊伍。
// 成功時 c 在隊伍狀態之後收到帶 name（好友名稱）的 Invited。
func (s *Service) CreateAndInvite(c *Client, p Profile, target int64, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.canEnter(c); err != nil {
		return err
	}
	to := s.clients[target]
	switch {
	case to == nil:
		return ErrOffline
	case s.joined[target] != nil:
		return ErrBusy
	}
	t := s.newTeam(false, slices.Max(append([]int{firstFloor}, p.Floors...)))
	t.name = p.Name + "的隊伍"
	s.add(t, c, p)
	// 建立者跟不上進度時 add 已把隊伍收掉。
	if s.joined[c.account] != t {
		return ErrStale
	}
	s.sendInvitation(t, t.leader, to)
	s.send(c, State{Invited: name})
	return nil
}

func (s *Service) sendInvitation(t *team, from *member, to *Client) {
	s.send(to, State{Invitation: &Invitation{Name: from.profile.Name, Code: t.code, Floor: t.floor}})
}

// FriendsChanged 通知在線的帳號好友清單有變動。
func (s *Service) FriendsChanged(accountID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.clients[accountID]; c != nil {
		s.send(c, State{FriendsChanged: true})
	}
}

// InParty 回報帳號是否在隊伍中。
func (s *Service) InParty(accountID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.joined[accountID] != nil
}
