// Package combat 是戰鬥引擎：以 tick 推進的狀態機。
//
// 引擎不做任何 I/O，也不讀系統時間；tick 由呼叫端呼叫 Step 推進，亂數由呼叫端注入，
// 因此相同的設定、亂數序列與指令序列一定得到相同結果。
// Battle 不可供多個 goroutine 同時使用。
package combat

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// Tick 是戰鬥內的時間單位，一個 tick 為 100ms。
type Tick int

// Random 產生 [0, 1) 的亂數；*math/rand/v2.Rand 符合此介面。
type Random interface {
	Float64() float64
}

// Rules 是整場戰鬥共用的數值。
type Rules struct {
	CriticalChance     float64 // 0 到 1
	CriticalMultiplier float64 // 至少 1
	WeaknessMultiplier float64 // 攻擊屬性命中弱點時的倍率，至少 1
	VarianceMin        float64 // 傷害浮動下限
	VarianceMax        float64 // 傷害浮動上限
}

// Attack 是一種攻擊動作的定義。
type Attack struct {
	Type       content.AttackType
	Multiplier float64
	Windup     Tick // 下指令到判定的時間，至少 1
	Recovery   Tick // 判定後到可行動的時間
}

// Fighter 是參戰者進場時的設定。
type Fighter struct {
	ID          string
	Team        string // 相同 Team 視為隊友
	MaxHP       int
	MaxSP       int
	Attack      int // 武器攻擊力
	Strength    int
	Defense     int
	Weaknesses  []content.AttackType
	BasicAttack Attack
}

// Phase 是參戰者目前在動作生命週期中的階段。
type Phase string

// 動作生命週期：PhaseReady → PhaseWindup → 判定 → PhaseRecovery → PhaseReady。
const (
	PhaseReady    Phase = "ready"
	PhaseWindup   Phase = "windup"
	PhaseRecovery Phase = "recovery"
	PhaseDefeated Phase = "defeated"
)

// State 是參戰者目前的狀態。
type State struct {
	HP    int
	SP    int
	Phase Phase
	// PhaseEnd 是目前階段結束的 tick：前搖時為判定的 tick，硬直時為恢復行動的 tick；
	// 其他階段為 0。
	PhaseEnd Tick
	TargetID string // 前搖中鎖定的目標
}

type fighter struct {
	Fighter
	State
}

// Battle 是一場戰鬥。
type Battle struct {
	rules Rules
	rng   Random
	tick  Tick
	order []*fighter // 進場順序，決定同一 tick 內的處理順序
	byID  map[string]*fighter
}

// New 建立一場戰鬥，起始 tick 為 0，所有人 HP、SP 全滿且可行動。
func New(rules Rules, fighters []Fighter, rng Random) (*Battle, error) {
	if rng == nil {
		return nil, errors.New("建立戰鬥：未提供亂數來源")
	}
	if err := rules.validate(); err != nil {
		return nil, fmt.Errorf("建立戰鬥：%w", err)
	}
	b := &Battle{rules: rules, rng: rng, byID: map[string]*fighter{}}
	for i, f := range fighters {
		if err := f.validate(); err != nil {
			return nil, fmt.Errorf("建立戰鬥：第 %d 位參戰者 %q：%w", i+1, f.ID, err)
		}
		if b.byID[f.ID] != nil {
			return nil, fmt.Errorf("建立戰鬥：參戰者 ID %q 重複", f.ID)
		}
		f.Weaknesses = slices.Clone(f.Weaknesses)
		entry := &fighter{Fighter: f, State: State{HP: f.MaxHP, SP: f.MaxSP, Phase: PhaseReady}}
		b.order = append(b.order, entry)
		b.byID[f.ID] = entry
	}
	return b, nil
}

// Tick 回傳最後一次 Step 處理的 tick。
func (b *Battle) Tick() Tick { return b.tick }

// State 回傳指定參戰者的狀態副本；找不到時第二個值為 false。
func (b *Battle) State(id string) (State, bool) {
	f, ok := b.byID[id]
	if !ok {
		return State{}, false
	}
	return f.State, true
}

func (r Rules) validate() error {
	switch {
	case !within(r.CriticalChance, 0, 1):
		return errors.New("暴擊率必須介於 0 到 1")
	case !within(r.CriticalMultiplier, 1, math.MaxFloat64):
		return errors.New("暴擊倍率必須至少為 1")
	case !within(r.WeaknessMultiplier, 1, math.MaxFloat64):
		return errors.New("弱點倍率必須至少為 1")
	case !within(r.VarianceMax, 0, math.MaxFloat64) || !within(r.VarianceMin, 0, r.VarianceMax) || r.VarianceMin == 0:
		return errors.New("傷害浮動必須滿足 0 < 下限 <= 上限")
	}
	return nil
}

func (f Fighter) validate() error {
	a := f.BasicAttack
	switch {
	case f.ID == "":
		return errors.New("缺少 ID")
	case f.Team == "":
		return errors.New("缺少隊伍")
	case f.MaxHP < 1:
		return errors.New("HP 上限必須至少為 1")
	case f.MaxSP < 0 || f.Attack < 0 || f.Strength < 0 || f.Defense < 0:
		return errors.New("SP、攻擊力、力量、防禦不可為負")
	case !within(a.Multiplier, 0, math.MaxFloat64) || a.Multiplier == 0:
		return errors.New("普通攻擊倍率必須大於 0")
	case a.Windup < 1:
		return errors.New("普通攻擊前搖必須至少 1 tick")
	case a.Recovery < 0:
		return errors.New("普通攻擊硬直不可為負")
	}
	return nil
}

// within 回報 v 是否在 [lo, hi] 內；NaN 一律回報 false。
func within(v, lo, hi float64) bool { return v >= lo && v <= hi }
