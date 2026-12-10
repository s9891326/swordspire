package account

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// FirstClear 是一個 BOSS 關的首殺紀錄（WLD-08）。
type FirstClear struct {
	Floor     int // 全塔序號
	ClearedAt time.Time
	Members   []RunMember // 依進場順序
}

// RecordFirstClear 在通過 BOSS 關時呼叫；這一關已有紀錄時不覆蓋。
func (l *Leaderboard) RecordFirstClear(ctx context.Context, floor int, members []RunMember) error {
	if floor < 1 || len(members) == 0 {
		return nil
	}
	first, err := l.store.SaveFirstClear(ctx, floor, members)
	if err != nil {
		return fmt.Errorf("保存首殺紀錄: %w", err)
	}
	if first {
		slog.Info("樓層首殺", "floor", floor, "members", len(members))
	}
	return nil
}

// FirstClears 依關卡由高到低列出首殺紀錄。
func (l *Leaderboard) FirstClears(ctx context.Context) ([]FirstClear, error) {
	out, err := l.store.FirstClears(ctx)
	if err != nil {
		return nil, fmt.Errorf("讀取首殺紀錄: %w", err)
	}
	return out, nil
}
