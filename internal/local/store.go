// Package local 是靜態網頁版的遊戲核心：把閘道、角色 API 與本機存檔組裝在同一個程序裡，
// 由 cmd/wasm 在瀏覽器執行（docs/requirements/08-static-web.md）。
package local

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/peer"
)

const (
	// AccountID 是本機玩家的帳號；靜態版沒有登入。
	AccountID = 1
	// saveVersion 是存檔格式的版本。格式改變時遞增，並在 decode 升級舊存檔。
	saveVersion = 1
	// receiptTTL 是請求編號的保存期限，與伺服器版相同。
	receiptTTL = 24 * time.Hour
)

// player 是本機玩家的帳號資料。
var player = account.Account{ID: AccountID, Username: "local"}

var (
	// ErrNewerSave 表示存檔由較新版本的遊戲寫入。
	ErrNewerSave = errors.New("存檔來自較新的遊戲版本，請重新整理網頁更新遊戲")
	// ErrBadSave 表示存檔內容損毀或不是遊戲的存檔。
	ErrBadSave = errors.New("存檔的格式不正確")

	errNoAccounts = errors.New("靜態版沒有帳號功能")
)

// Disk 保存整份存檔。
type Disk interface {
	// Load 讀取存檔；沒有存檔時回傳 nil。
	Load(ctx context.Context) ([]byte, error)
	// Save 以 data 取代整份存檔；回傳錯誤時原本的存檔不變。
	Save(ctx context.Context, data []byte) error
}

// save 是存檔的內容。
type save struct {
	Version   int                  `json:"version"`
	Character *account.Character   `json:"character,omitempty"`
	LastID    int64                `json:"last_id"` // 最後給出的裝備編號
	Receipts  map[string]time.Time `json:"receipts,omitempty"`
	Secrets   map[string][]byte    `json:"secrets,omitempty"`
	Runs      []run                `json:"runs,omitempty"` // 依最高關由高到低
	Clears    []account.FirstClear `json:"clears,omitempty"`
	Friends   []peer.Friend        `json:"friends,omitempty"` // 依加入順序
}

// run 是一趟爬塔的紀錄。
type run struct {
	account.TowerRun
	EndedAt time.Time
}

// Store 把所有資料放在一份存檔裡，每次修改都整份寫入；可由多個 goroutine 同時使用。
// 它實作 account 的各個儲存介面，只有一個帳號 AccountID。
type Store struct {
	disk Disk
	now  func() time.Time

	mu sync.Mutex
	// data 是已寫入的存檔；讀寫都在解碼出來的副本上進行，不與呼叫端共用資料。
	data []byte
}

// Open 讀取 disk 上的存檔，沒有時從空的存檔開始。
func Open(ctx context.Context, disk Disk) (*Store, error) {
	data, err := disk.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("讀取存檔: %w", err)
	}
	s := &Store{disk: disk, now: time.Now, data: data}
	if data == nil {
		s.data, err = json.Marshal(save{Version: saveVersion})
		if err != nil {
			return nil, fmt.Errorf("建立存檔: %w", err)
		}
	}
	if _, err := decode(s.data); err != nil {
		return nil, err
	}
	return s, nil
}

// decode 解析存檔並檢查版本。
func decode(data []byte) (save, error) {
	var out save
	if err := json.Unmarshal(data, &out); err != nil {
		return save{}, fmt.Errorf("%w: %w", ErrBadSave, err)
	}
	if out.Version > saveVersion {
		return save{}, ErrNewerSave
	}
	if out.Version < 1 {
		return save{}, ErrBadSave
	}
	return out, nil
}

// update 在副本上執行 change，寫入成功後才成為目前的狀態。
func (s *Store) update(ctx context.Context, change func(*save) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := decode(s.data)
	if err != nil {
		return err
	}
	if err := change(&next); err != nil {
		return err
	}
	data, err := json.Marshal(next)
	if err != nil {
		return fmt.Errorf("編碼存檔: %w", err)
	}
	if err := s.disk.Save(ctx, data); err != nil {
		return fmt.Errorf("寫入存檔: %w", err)
	}
	s.data = data
	return nil
}

// view 解碼出目前狀態的副本。
func (s *Store) view() (save, error) {
	s.mu.Lock()
	data := s.data
	s.mu.Unlock()
	return decode(data)
}

// Export 回傳整份存檔。
func (s *Store) Export() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.data)
}

// Import 以 data 取代整份存檔。check 檢查裡面的角色；任何一步失敗時存檔不變。
func (s *Store) Import(ctx context.Context, data []byte, check func(account.Character) error) error {
	next, err := decode(data)
	if err != nil {
		return err
	}
	if next.Character == nil {
		return fmt.Errorf("%w: 沒有角色", ErrBadSave)
	}
	if err := check(*next.Character); err != nil {
		return fmt.Errorf("%w: %w", ErrBadSave, err)
	}
	for _, e := range next.Character.Equipment {
		next.LastID = max(next.LastID, e.ID) // 新裝備的編號不可與現有的重複
	}
	return s.update(ctx, func(current *save) error {
		*current = next
		return nil
	})
}

// CreateAccount 不支援：靜態版沒有帳號。
func (s *Store) CreateAccount(context.Context, string, string) (account.Account, error) {
	return account.Account{}, errNoAccounts
}

// Credentials 不支援：靜態版沒有帳號。
func (s *Store) Credentials(context.Context, string) (account.Account, string, error) {
	return account.Account{}, "", account.ErrNotFound
}

// CreateSession 不支援：靜態版沒有帳號。
func (s *Store) CreateSession(context.Context, []byte, int64, time.Time, time.Time) error {
	return errNoAccounts
}

// SessionAccount 一律回傳本機玩家：能執行這個程式的人就是存檔的主人。
func (s *Store) SessionAccount(context.Context, []byte, time.Time) (account.Account, error) {
	return player, nil
}

// DeleteSession 沒有作用：靜態版沒有登入。
func (s *Store) DeleteSession(context.Context, []byte) error { return nil }

// CreateCharacter 新增角色；已有角色時回傳 account.ErrCharacterExists。
func (s *Store) CreateCharacter(ctx context.Context, accountID int64, c account.Character) error {
	if accountID != AccountID {
		return account.ErrNotFound
	}
	return s.update(ctx, func(next *save) error {
		if next.Character != nil {
			return account.ErrCharacterExists
		}
		c.Equipment = slices.Clone(c.Equipment)
		next.Character = &c
		next.normalize()
		return nil
	})
}

// Character 取得本機玩家的角色；沒有時回傳 account.ErrNoCharacter。
func (s *Store) Character(_ context.Context, accountID int64) (account.Character, error) {
	current, err := s.view()
	if err != nil {
		return account.Character{}, err
	}
	if accountID != AccountID || current.Character == nil {
		return account.Character{}, account.ErrNoCharacter
	}
	return *current.Character, nil
}

// UpdateCharacter 套用 change 並保存；change 或寫入失敗時狀態不變。
func (s *Store) UpdateCharacter(ctx context.Context, accountID int64, change func(*account.Character) error) (account.Character, error) {
	return s.UpdateCharacterOnce(ctx, accountID, "", change)
}

// UpdateCharacterOnce 同 UpdateCharacter，但同一個 requestID 只會執行一次；空字串不記錄。
func (s *Store) UpdateCharacterOnce(ctx context.Context, accountID int64, requestID string, change func(*account.Character) error) (account.Character, error) {
	if accountID != AccountID {
		return account.Character{}, account.ErrNoCharacter
	}
	err := s.update(ctx, func(next *save) error {
		if next.Character == nil {
			return account.ErrNoCharacter
		}
		if requestID != "" {
			now := s.now()
			maps.DeleteFunc(next.Receipts, func(_ string, at time.Time) bool { return now.Sub(at) > receiptTTL })
			if _, done := next.Receipts[requestID]; done {
				return nil
			}
			if next.Receipts == nil {
				next.Receipts = map[string]time.Time{}
			}
			next.Receipts[requestID] = now
		}
		name := next.Character.Name
		if err := change(next.Character); err != nil {
			return err
		}
		next.Character.Name = name // 名稱不會被修改
		next.normalize()
		return nil
	})
	if err != nil {
		return account.Character{}, fmt.Errorf("更新角色: %w", err)
	}
	return s.Character(ctx, accountID)
}

// normalize 整理角色資料，讓讀出來的內容與伺服器版一致：
// 移除歸零的道具、為新裝備編號、補上預設的品質與起始關。
func (s *save) normalize() {
	c := s.Character
	maps.DeleteFunc(c.Items, func(_ string, n int) bool { return n == 0 })
	for i := range c.Equipment {
		e := &c.Equipment[i]
		if e.ID == 0 {
			s.LastID++
			e.ID = s.LastID
		}
		if e.Quality == 0 {
			e.Quality = 100
		}
	}
	slices.SortStableFunc(c.Equipment, func(a, b account.Equipment) int { return cmp.Compare(a.ID, b.ID) })
	if len(c.UnlockedStages) == 0 {
		c.UnlockedStages = []int{1}
	}
	if c.Items == nil {
		c.Items = map[string]int{}
	}
	if c.Proficiency == nil {
		c.Proficiency = map[string]int{}
	}
}

// Secret 回傳名為 name 的機密值；還沒有時先把 candidate 存進去再回傳。
func (s *Store) Secret(ctx context.Context, name string, candidate []byte) ([]byte, error) {
	current, err := s.view()
	if err != nil {
		return nil, err
	}
	if value, ok := current.Secrets[name]; ok {
		return value, nil
	}
	var out []byte
	err = s.update(ctx, func(next *save) error {
		if next.Secrets == nil {
			next.Secrets = map[string][]byte{}
		}
		if _, ok := next.Secrets[name]; !ok {
			next.Secrets[name] = candidate
		}
		out = slices.Clone(next.Secrets[name])
		return nil
	})
	return out, err
}

// Friends 列出好友名單（WEB-08）。
func (s *Store) Friends(context.Context) ([]peer.Friend, error) {
	current, err := s.view()
	return current.Friends, err
}

// SaveFriends 以 friends 取代好友名單。
func (s *Store) SaveFriends(ctx context.Context, friends []peer.Friend) error {
	return s.update(ctx, func(next *save) error {
		next.Friends = friends
		return nil
	})
}

// SaveRun 保存一趟爬塔，只保留最好的 account.LeaderboardSize 趟；沒有角色時不保存。
func (s *Store) SaveRun(ctx context.Context, r account.TowerRun) error {
	return s.update(ctx, func(next *save) error {
		if next.Character == nil {
			return nil
		}
		next.Runs = append(next.Runs, run{TowerRun: r, EndedAt: s.now().UTC()})
		slices.SortStableFunc(next.Runs, func(a, b run) int {
			return cmp.Or(cmp.Compare(b.BestFloor, a.BestFloor), a.EndedAt.Compare(b.EndedAt))
		})
		next.Runs = next.Runs[:min(len(next.Runs), account.LeaderboardSize)]
		return nil
	})
}

// Leaderboard 回傳個人最好的 limit 趟，依最高關由高到低、結束時間由早到晚排序。
func (s *Store) Leaderboard(_ context.Context, limit int) ([]account.RankEntry, error) {
	current, err := s.view()
	if err != nil || current.Character == nil {
		return nil, err
	}
	c := current.Character
	var out []account.RankEntry
	for _, r := range current.Runs[:min(len(current.Runs), limit)] {
		titleSelf(r.Members, c.Title)
		out = append(out, account.RankEntry{
			AccountID: AccountID, Name: c.Name, Level: c.Level, Title: c.Title, Run: r.TowerRun, EndedAt: r.EndedAt,
		})
	}
	return out, nil
}

// SaveFirstClear 保存自己第一次通過 BOSS 關的紀錄，已有紀錄時不覆蓋；回傳是否寫入。
func (s *Store) SaveFirstClear(ctx context.Context, floor int, members []account.RunMember) (bool, error) {
	saved := false
	err := s.update(ctx, func(next *save) error {
		known := slices.ContainsFunc(next.Clears, func(f account.FirstClear) bool { return f.Floor == floor })
		if next.Character == nil || known {
			return nil
		}
		next.Clears = append(next.Clears, account.FirstClear{Floor: floor, ClearedAt: s.now().UTC(), Members: members})
		slices.SortFunc(next.Clears, func(a, b account.FirstClear) int { return cmp.Compare(b.Floor, a.Floor) })
		saved = true
		return nil
	})
	return saved && err == nil, err
}

// FirstClears 依關卡由高到低列出首次通過的紀錄。
func (s *Store) FirstClears(context.Context) ([]account.FirstClear, error) {
	current, err := s.view()
	if err != nil {
		return nil, err
	}
	if c := current.Character; c != nil {
		for _, f := range current.Clears {
			titleSelf(f.Members, c.Title)
		}
	}
	return current.Clears, nil
}

// titleSelf 為 members 裡的自己補上目前的稱號；其他人的稱號無從得知。
func titleSelf(members []account.RunMember, title string) {
	for i := range members {
		if members[i].AccountID == AccountID {
			members[i].Title = title
		}
	}
}

var (
	_ account.Store          = (*Store)(nil)
	_ account.CharacterStore = (*Store)(nil)
	_ account.SecretStore    = (*Store)(nil)
	_ account.RunStore       = (*Store)(nil)
)
