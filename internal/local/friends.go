package local

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/peer"
)

// 好友 API（WEB-08）。格式與伺服器版相同，另有 code：靜態版以好友碼指定對象。

type friendBody struct {
	Code   string           `json:"code"`
	Name   string           `json:"name"` // 還沒連上過時為空
	Level  int              `json:"level"`
	Weapon string           `json:"weapon"`
	Status account.Presence `json:"status,omitempty"` // 只有雙方都加入的好友才有
}

type friendsBody struct {
	Code       string       `json:"code"` // 自己的好友碼
	Friends    []friendBody `json:"friends"`
	Incoming   []friendBody `json:"incoming"` // 靜態版沒有收到的邀請
	Outgoing   []friendBody `json:"outgoing"` // 已加入、對方還沒加自己
	MaxFriends int          `json:"max_friends"`
}

type friendsAPI struct {
	node    *peer.Node
	content *content.Content
}

func (a friendsAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/friends", a.list)
	mux.HandleFunc("POST /api/friends/request", a.action(a.node.AddFriend))
	mux.HandleFunc("POST /api/friends/cancel", a.action(a.node.RemoveFriend))
	mux.HandleFunc("POST /api/friends/remove", a.action(a.node.RemoveFriend))
}

func (a friendsAPI) list(w http.ResponseWriter, _ *http.Request) {
	out := friendsBody{
		Code: a.node.Code(), Friends: []friendBody{}, Incoming: []friendBody{}, Outgoing: []friendBody{}, MaxFriends: peer.MaxFriends,
	}
	for _, f := range a.node.Friends() {
		body := friendBody{Code: f.Code, Name: f.Name, Level: f.Level, Weapon: a.content.Weapons[f.WeaponID].Name}
		if !f.Mutual {
			out.Outgoing = append(out.Outgoing, body)
			continue
		}
		body.Status = f.Status
		out.Friends = append(out.Friends, body)
	}
	writeJSON(w, http.StatusOK, out)
}

// action 執行改變名單的操作，成功後回傳更新的清單。
func (a friendsAPI) action(act func(ctx context.Context, code string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name string `json:"name"` // 好友碼；欄位名稱與伺服器版相同
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			writeJSON(w, http.StatusBadRequest, errorBody{Code: "invalid_input", Message: "內容必須是 JSON 物件"})
			return
		}
		if err := act(r.Context(), in.Name); err != nil {
			writeFriendFailure(w, err)
			return
		}
		a.list(w, r)
	}
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeFriendFailure(w http.ResponseWriter, err error) {
	for _, known := range []error{
		peer.ErrBadFriendCode, peer.ErrAlreadyAdded, peer.ErrUnknownFriend, peer.ErrFriendsFull,
		account.ErrFriendSelf, account.ErrAlreadyFriends,
	} {
		if errors.Is(err, known) {
			writeJSON(w, http.StatusConflict, errorBody{Code: "friend_rejected", Message: known.Error()})
			return
		}
	}
	slog.Error("修改好友失敗", "error", err)
	writeJSON(w, http.StatusInternalServerError, errorBody{Code: "internal", Message: "無法保存好友名單，請稍後再試"})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // 寫進記憶體，不會失敗
}
