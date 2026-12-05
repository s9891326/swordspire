package party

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
	s.send(to, State{Invitation: &Invitation{Name: m.profile.Name, Code: t.code, Floor: t.floor}})
	return nil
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
