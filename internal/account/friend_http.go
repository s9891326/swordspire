package account

import (
	"context"
	"errors"
	"net/http"
)

// Presence 是好友的線上狀態（PTY-17）。
type Presence string

const (
	PresenceOffline Presence = "offline"
	PresenceTown    Presence = "town"  // 在城鎮
	PresenceParty   Presence = "party" // 在隊伍中、尚未出發
	PresenceRun     Presence = "run"   // 爬塔中
)

type friendBody struct {
	Name   string   `json:"name"`
	Level  int      `json:"level"`
	Weapon string   `json:"weapon"`           // 武器名稱
	Status Presence `json:"status,omitempty"` // 只有好友才有
}

type friendsBody struct {
	Friends    []friendBody `json:"friends"`
	Incoming   []friendBody `json:"incoming"`
	Outgoing   []friendBody `json:"outgoing"`
	MaxFriends int          `json:"max_friends"`
}

type friendRequest struct {
	Name string `json:"name"`
}

// 好友操作的錯誤對應的狀態碼與錯誤碼。
var friendFailures = []struct {
	err    error
	status int
	code   string
}{
	{ErrFriendNotFound, http.StatusNotFound, "friend_not_found"},
	{ErrFriendSelf, http.StatusBadRequest, "invalid_input"},
	{ErrAlreadyFriends, http.StatusConflict, "already_friends"},
	{ErrAlreadyRequested, http.StatusConflict, "already_requested"},
	{ErrNoRequest, http.StatusConflict, "no_request"},
	{ErrNotFriends, http.StatusConflict, "not_friends"},
	{ErrFriendsFull, http.StatusConflict, "friends_full"},
	{ErrTargetFriendsFull, http.StatusConflict, "target_friends_full"},
	{ErrRequestsFull, http.StatusConflict, "requests_full"},
	{ErrTargetRequestsFull, http.StatusConflict, "target_requests_full"},
}

func writeFriendFailure(w http.ResponseWriter, err error) {
	for _, f := range friendFailures {
		if errors.Is(err, f.err) {
			writeError(w, f.status, f.code, f.err.Error())
			return
		}
	}
	writeFailure(w, err)
}

func (a *api) friends(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	a.writeFriends(w, r, identity.Account.ID)
}

// friendAction 以內文的角色名稱執行 act，通知對方後回傳更新的清單。
func (a *api) friendAction(act func(context.Context, int64, string) (int64, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		identity, err := a.service.Authenticate(r.Context(), Token(r))
		if err != nil {
			writeFailure(w, err)
			return
		}
		var in friendRequest
		if !readJSON(w, r, &in, "內容必須是含字串 name 的 JSON 物件") {
			return
		}
		other, err := act(r.Context(), identity.Account.ID, in.Name)
		if err != nil {
			writeFriendFailure(w, err)
			return
		}
		if a.opts.OnFriendChange != nil {
			a.opts.OnFriendChange(other)
		}
		a.writeFriends(w, r, identity.Account.ID)
	}
}

func (a *api) writeFriends(w http.ResponseWriter, r *http.Request, accountID int64) {
	entries, err := a.opts.Friends.List(r.Context(), accountID)
	if err != nil {
		writeFriendFailure(w, err)
		return
	}
	out := friendsBody{Friends: []friendBody{}, Incoming: []friendBody{}, Outgoing: []friendBody{}, MaxFriends: MaxFriends}
	for _, e := range entries {
		body := friendBody{Name: e.Name, Level: e.Level, Weapon: a.opts.Characters.content.Weapons[e.WeaponID].Name}
		switch e.State {
		case LinkFriends:
			body.Status = PresenceOffline
			if a.opts.Presence != nil {
				body.Status = a.opts.Presence(e.AccountID)
			}
			out.Friends = append(out.Friends, body)
		case LinkIncoming:
			out.Incoming = append(out.Incoming, body)
		case LinkOutgoing:
			out.Outgoing = append(out.Outgoing, body)
		}
	}
	writeJSON(w, http.StatusOK, out)
}
