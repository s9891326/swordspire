package account

import (
	"net/http"
	"time"
)

type rankMemberBody struct {
	Name       string `json:"name"`
	Title      string `json:"title,omitempty"` // 目前掛上的稱號
	Weapon     string `json:"weapon"`
	WeaponKind string `json:"weapon_kind,omitempty"`
}

type rankBody struct {
	Rank      int              `json:"rank"`
	Name      string           `json:"name"`
	Title     string           `json:"title,omitempty"`
	Level     int              `json:"level"`
	Self      bool             `json:"self"`
	Floor     int              `json:"floor"`     // 最高通過關（全塔序號）
	EndFloor  int              `json:"end_floor"` // 全滅時是倒下的關
	Wiped     bool             `json:"wiped"`
	EndedAt   time.Time        `json:"ended_at"`
	Members   []rankMemberBody `json:"members"`
	StartFrom int              `json:"start_floor"`
}

type firstClearBody struct {
	Floor     int              `json:"floor"`
	ClearedAt time.Time        `json:"cleared_at"`
	Self      bool             `json:"self"` // 自己在這支隊伍裡
	Members   []rankMemberBody `json:"members"`
}

type leaderboardBody struct {
	Entries     []rankBody       `json:"entries"`
	FirstClears []firstClearBody `json:"first_clears"` // 依關卡由高到低（WLD-08）
}

// leaderboard 回傳爬塔排行榜與樓層首殺紀錄，需登入。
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
	clears, err := a.opts.Leaderboard.FirstClears(r.Context())
	if err != nil {
		writeFailure(w, err)
		return
	}
	body := leaderboardBody{
		Entries:     make([]rankBody, 0, len(entries)),
		FirstClears: make([]firstClearBody, 0, len(clears)),
	}
	for i, e := range entries {
		body.Entries = append(body.Entries, rankBody{
			Rank: i + 1, Name: e.Name, Title: a.title(e.Title), Level: e.Level, Self: e.AccountID == identity.Account.ID,
			Floor: e.Run.BestFloor, EndFloor: e.Run.EndFloor, Wiped: e.Run.Wiped, EndedAt: e.EndedAt.UTC(),
			Members: a.rankMembers(e.Run.Members), StartFrom: e.Run.StartFloor,
		})
	}
	for _, f := range clears {
		out := firstClearBody{Floor: f.Floor, ClearedAt: f.ClearedAt.UTC(), Members: a.rankMembers(f.Members)}
		for _, m := range f.Members {
			out.Self = out.Self || m.AccountID == identity.Account.ID
		}
		body.FirstClears = append(body.FirstClears, out)
	}
	writeJSON(w, http.StatusOK, body)
}

func (a *api) rankMembers(members []RunMember) []rankMemberBody {
	out := make([]rankMemberBody, 0, len(members))
	for _, m := range members {
		out = append(out, rankMemberBody{Name: m.Name, Title: a.title(m.Title), Weapon: m.Weapon, WeaponKind: m.WeaponKind})
	}
	return out
}

// title 把成就 ID 換成稱號文字。
func (a *api) title(id string) string {
	if a.opts.Characters == nil {
		return ""
	}
	return a.opts.Characters.content.Title(id)
}
