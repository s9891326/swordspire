package account

import (
	"net/http"
	"time"
)

type rankMemberBody struct {
	Name       string `json:"name"`
	Weapon     string `json:"weapon"`
	WeaponKind string `json:"weapon_kind,omitempty"`
}

type rankBody struct {
	Rank      int              `json:"rank"`
	Name      string           `json:"name"`
	Level     int              `json:"level"`
	Self      bool             `json:"self"`
	Floor     int              `json:"floor"`     // 最高通過關（全塔序號）
	EndFloor  int              `json:"end_floor"` // 全滅時是倒下的關
	Wiped     bool             `json:"wiped"`
	EndedAt   time.Time        `json:"ended_at"`
	Members   []rankMemberBody `json:"members"`
	StartFrom int              `json:"start_floor"`
}

type leaderboardBody struct {
	Entries []rankBody `json:"entries"`
}

// leaderboard 回傳爬塔排行榜，需登入。
func (a *api) leaderboard(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	entries, err := a.opts.Leaderboard.Top(r.Context())
	if err != nil {
		writeFailure(w, err)
		return
	}
	body := leaderboardBody{Entries: make([]rankBody, 0, len(entries))}
	for i, e := range entries {
		members := make([]rankMemberBody, 0, len(e.Run.Members))
		for _, m := range e.Run.Members {
			members = append(members, rankMemberBody{Name: m.Name, Weapon: m.Weapon, WeaponKind: m.WeaponKind})
		}
		body.Entries = append(body.Entries, rankBody{
			Rank: i + 1, Name: e.Name, Level: e.Level, Self: e.AccountID == identity.Account.ID,
			Floor: e.Run.BestFloor, EndFloor: e.Run.EndFloor, Wiped: e.Run.Wiped, EndedAt: e.EndedAt.UTC(),
			Members: members, StartFrom: e.Run.StartFloor,
		})
	}
	writeJSON(w, http.StatusOK, body)
}
