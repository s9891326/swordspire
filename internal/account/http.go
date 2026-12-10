package account

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
)

const (
	// CookieName 是放 session token 的 cookie。
	CookieName = "swordspire_session"

	maxBody = 4096
)

// HandlerOptions 設定 HTTP API。
type HandlerOptions struct {
	// SecureCookie 讓瀏覽器只在 HTTPS（與 localhost）傳送 cookie。
	SecureCookie bool
	// OnLogout 在 session 失效後呼叫，用來中斷它的即時連線。
	OnLogout func(sessionID string)
	// Characters 非 nil 時提供角色 API。
	Characters *Characters
	// Friends 非 nil 且有 Characters 時提供好友 API。
	Friends *Friends
	// Presence 回傳好友的線上狀態，nil 時一律視為離線。
	Presence func(accountID int64) Presence
	// OnFriendChange 在對方的好友清單變動後呼叫。
	OnFriendChange func(accountID int64)
	// Leaderboard 非 nil 時提供 GET /api/leaderboard（WLD-16）。
	Leaderboard *Leaderboard
	// Busy 非 nil 且回傳 true 時，這個帳號正在爬塔（含整備點），不能分配屬性、換裝、買賣與製作。
	Busy func(accountID int64) bool
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type accountBody struct {
	Username string `json:"username"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type api struct {
	service *Service
	opts    HandlerOptions
}

// NewHandler 提供 /api/register、/api/login、/api/logout、/api/session 與 /api/character。
func NewHandler(service *Service, opts HandlerOptions) http.Handler {
	a := &api{service: service, opts: opts}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/register", a.register)
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("GET /api/session", a.session)
	if opts.Characters != nil {
		mux.HandleFunc("GET /api/character", a.character)
		mux.HandleFunc("POST /api/character", a.createCharacter)
		mux.HandleFunc("POST /api/character/attributes", a.idle(a.allocate))
		mux.HandleFunc("POST /api/character/equipment", a.idle(a.equip))
		mux.HandleFunc("POST /api/character/skills", a.idle(a.loadout))
		mux.HandleFunc("POST /api/character/lock", a.lock)
		mux.HandleFunc("GET /api/achievements", a.achievements)
		mux.HandleFunc("POST /api/character/title", a.setTitle)
		mux.HandleFunc("GET /api/moves", a.moves)
		mux.HandleFunc("GET /api/quests", a.quests)
		mux.HandleFunc("POST /api/quests/claim", a.idle(a.claimQuest))
		mux.HandleFunc("GET /api/shop", a.shop)
		mux.HandleFunc("POST /api/shop/buy", a.idle(a.buy))
		mux.HandleFunc("POST /api/shop/sell", a.idle(a.sell))
		mux.HandleFunc("GET /api/recipes", a.recipes)
		mux.HandleFunc("POST /api/craft", a.idle(a.craft))
		mux.HandleFunc("GET /api/enhance", a.enhanceRules)
		mux.HandleFunc("POST /api/enhance", a.idle(a.enhance))
		mux.HandleFunc("POST /api/dismantle", a.idle(a.dismantle))
	}
	if opts.Leaderboard != nil {
		mux.HandleFunc("GET /api/leaderboard", a.leaderboard)
	}
	if opts.Characters != nil && opts.Friends != nil {
		mux.HandleFunc("GET /api/friends", a.friends)
		for path, act := range map[string]func(context.Context, int64, string) (int64, error){
			"request": opts.Friends.Request, "accept": opts.Friends.Accept, "decline": opts.Friends.Decline,
			"cancel": opts.Friends.Cancel, "remove": opts.Friends.Remove,
		} {
			mux.HandleFunc("POST /api/friends/"+path, a.friendAction(act))
		}
	}
	return mux
}

// Token 取出請求帶的 session token，沒有時回傳空字串。
func Token(r *http.Request) string {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func (a *api) register(w http.ResponseWriter, r *http.Request) {
	c, ok := readCredentials(w, r)
	if !ok {
		return
	}
	created, err := a.service.Register(r.Context(), c.Username, c.Password)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, accountBody{Username: created.Username})
}

func (a *api) login(w http.ResponseWriter, r *http.Request) {
	c, ok := readCredentials(w, r)
	if !ok {
		return
	}
	token, found, err := a.service.Login(r.Context(), c.Username, c.Password)
	if err != nil {
		writeFailure(w, err)
		return
	}
	http.SetCookie(w, a.cookie(token, int(SessionTTL.Seconds())))
	writeJSON(w, http.StatusOK, accountBody{Username: found.Username})
}

func (a *api) logout(w http.ResponseWriter, r *http.Request) {
	if token := Token(r); token != "" {
		id, err := a.service.Logout(r.Context(), token)
		if err != nil {
			writeFailure(w, err)
			return
		}
		if a.opts.OnLogout != nil {
			a.opts.OnLogout(id)
		}
	}
	http.SetCookie(w, a.cookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) session(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, accountBody{Username: identity.Account.Username})
}

// cookie 建立 session cookie；maxAge 為負值代表刪除。
func (a *api) cookie(token string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: CookieName, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: a.opts.SecureCookie, SameSite: http.SameSiteStrictMode,
	}
}

// readCredentials 讀取帳號密碼；格式錯誤時寫出回應並回傳 false。
func readCredentials(w http.ResponseWriter, r *http.Request) (credentials, bool) {
	var c credentials
	ok := readJSON(w, r, &c, "內容必須是含 username 與 password 的 JSON 物件")
	return c, ok
}

// readJSON 把請求內文讀進 v；格式錯誤時以 invalid 為訊息寫出回應並回傳 false。
func readJSON(w http.ResponseWriter, r *http.Request, v any, invalid string) bool {
	// 要求 JSON 類型：跨來源網頁送這種請求需要預檢，而伺服器不允許。
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "invalid_input", "Content-Type 必須是 application/json")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	d.DisallowUnknownFields()
	err := d.Decode(v)
	if err == nil {
		if _, extra := d.Token(); extra != io.EOF {
			err = errors.New("多餘的內容")
		}
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", invalid)
		return false
	}
	return true
}

func writeFailure(w http.ResponseWriter, err error) {
	var input *InputError
	switch {
	case errors.As(err, &input):
		writeError(w, http.StatusBadRequest, "invalid_input", input.Message)
	case errors.Is(err, ErrUsernameTaken):
		writeError(w, http.StatusConflict, "username_taken", ErrUsernameTaken.Error())
	case errors.Is(err, ErrNoCharacter):
		writeError(w, http.StatusNotFound, "no_character", ErrNoCharacter.Error())
	case errors.Is(err, ErrCharacterExists):
		writeError(w, http.StatusConflict, "character_exists", ErrCharacterExists.Error())
	case errors.Is(err, ErrNameTaken):
		writeError(w, http.StatusConflict, "name_taken", ErrNameTaken.Error())
	case errors.Is(err, ErrBadCredentials):
		writeError(w, http.StatusUnauthorized, "bad_credentials", ErrBadCredentials.Error())
	case errors.Is(err, ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "unauthorized", ErrUnauthorized.Error())
	default:
		slog.Error("帳號請求失敗", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "伺服器發生錯誤")
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Code: code, Message: message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	// 寫入失敗代表客戶端已斷線，無需處理。
	_ = json.NewEncoder(w).Encode(body)
}

// idle 在帳號正在爬塔時拒絕改變角色的操作（分配屬性、換裝、買賣）。
func (a *api) idle(next http.HandlerFunc) http.HandlerFunc {
	if a.opts.Busy == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		identity, err := a.service.Authenticate(r.Context(), Token(r))
		if err != nil {
			writeFailure(w, err)
			return
		}
		if a.opts.Busy(identity.Account.ID) {
			writeError(w, http.StatusConflict, "in_run", "爬塔期間不能分配屬性、換裝、買賣、製作或強化，回城後再整理")
			return
		}
		next(w, r)
	}
}
