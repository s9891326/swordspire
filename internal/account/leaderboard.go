package account

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// LeaderboardSize 是排行榜列出的角色數上限（WLD-16）。
const LeaderboardSize = 50

// TowerRun 是一趟爬塔的紀錄（WLD-16）；關都是全塔序號。
type TowerRun struct {
	StartFloor int
	BestFloor  int // 這一趟通過的最高關
	EndFloor   int // 全滅時是倒下的關，回城時同 BestFloor
	Wiped      bool
	Members    []RunMember // 依進場順序
}

// RunMember 是一趟爬塔的隊員與結束當下的主手武器。
type RunMember struct {
	AccountID  int64 // 保存時用來找到角色
	Name       string
	Weapon     string // 武器名稱；碎裂或徒手時是拳頭
	WeaponKind string // 武器種類，徒手時為空
	Title      string // 查詢時帶出目前掛上稱號的成就 ID；保存時不用
}

// RankEntry 是排行榜的一列：一個角色與它的最佳一趟。
type RankEntry struct {
	AccountID int64
	Name      string // 目前的角色名稱
	Level     int    // 目前等級
	Title     string // 目前掛上稱號的成就 ID
	Run       TowerRun
	EndedAt   time.Time
}

// RunStore 保存與查詢爬塔紀錄。
type RunStore interface {
	// SaveRun 在單一 transaction 中保存一趟紀錄；隊員以帳號找角色，沒有角色的隊員略過。
	SaveRun(ctx context.Context, run TowerRun) error
	// Leaderboard 回傳每個角色的最佳一趟（最高關最高，相同時較早結束），
	// 依最高關由高到低、結束時間由早到晚排序，最多 limit 列。
	Leaderboard(ctx context.Context, limit int) ([]RankEntry, error)
	// SaveFirstClear 保存 BOSS 關的首殺紀錄，已有紀錄時不覆蓋；回傳是否寫入。
	SaveFirstClear(ctx context.Context, floor int, members []RunMember) (bool, error)
	// FirstClears 依關卡由高到低列出首殺紀錄。
	FirstClears(ctx context.Context) ([]FirstClear, error)
}

// Leaderboard 管理爬塔排行榜（WLD-16）。
type Leaderboard struct {
	store RunStore
}

// NewLeaderboard 建立 Leaderboard。
func NewLeaderboard(store RunStore) *Leaderboard {
	return &Leaderboard{store: store}
}

// Record 保存一趟爬塔；一關都沒通過或沒有隊員時不保存。
func (l *Leaderboard) Record(ctx context.Context, run TowerRun) error {
	if run.BestFloor < 1 || len(run.Members) == 0 {
		return nil
	}
	if !run.Wiped || run.EndFloor < 1 {
		run.EndFloor = run.BestFloor
	}
	run.StartFloor = max(1, run.StartFloor)
	if err := l.store.SaveRun(ctx, run); err != nil {
		return fmt.Errorf("保存爬塔紀錄: %w", err)
	}
	slog.Info("爬塔紀錄已保存", "best", run.BestFloor, "wiped", run.Wiped, "members", len(run.Members))
	return nil
}

// Top 回傳排行榜的前 LeaderboardSize 名。
func (l *Leaderboard) Top(ctx context.Context) ([]RankEntry, error) {
	entries, err := l.store.Leaderboard(ctx, LeaderboardSize)
	if err != nil {
		return nil, fmt.Errorf("讀取排行榜: %w", err)
	}
	return entries, nil
}
