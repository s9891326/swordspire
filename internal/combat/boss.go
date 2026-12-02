package combat

import (
	"errors"
	"fmt"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// BossPhase 是 BOSS 的後續階段：HP 降到上限的 HPBelow 倍（含）以下時，招式組換成 Moves。
type BossPhase struct {
	HPBelow float64 // 大於 0、小於 1，且比前一階段小
	Moves   []Move  // 必須是同一參戰者的劍技
	Line    string  // 進入階段時的台詞
}

// Enrage 是狂暴：戰鬥的 tick 到達 After 時生效，之後每段判定的傷害乘上 Multiplier。
type Enrage struct {
	After      Tick    // 至少 1
	Multiplier float64 // 至少 1
	Line       string
}

// validatePhases 檢查階段與狂暴的設定；skills 是參戰者擁有的劍技 ID。
func (f Fighter) validatePhases(skills map[string]bool) error {
	if (len(f.Phases) > 0 || f.Enrage != nil) && len(f.Moves) == 0 {
		return errors.New("階段與狂暴只能用在由 AI 控制的怪物")
	}
	prev := 1.0
	for i, p := range f.Phases {
		if !(p.HPBelow > 0 && p.HPBelow < prev) {
			return fmt.Errorf("第 %d 階段的 HP 門檻必須大於 0 且小於前一階段", i+2)
		}
		prev = p.HPBelow
		if len(p.Moves) == 0 {
			return fmt.Errorf("第 %d 階段沒有招式", i+2)
		}
		if err := validateMoves(p.Moves, skills); err != nil {
			return fmt.Errorf("第 %d 階段：%w", i+2, err)
		}
	}
	if e := f.Enrage; e != nil && (e.After < 1 || !within(e.Multiplier, 1, 1e9)) {
		return errors.New("狂暴時限必須至少 1 tick，倍率必須至少為 1")
	}
	return nil
}

func (f Fighter) clonePhases() []BossPhase {
	out := slices.Clone(f.Phases)
	for i := range out {
		out[i].Moves = slices.Clone(out[i].Moves)
	}
	return out
}

// PhaseOf 回傳參戰者目前的階段，從 1 起算；找不到時為 0。
func (b *Battle) PhaseOf(id string) int {
	f, ok := b.byID[id]
	if !ok {
		return 0
	}
	return f.phase + 1
}

// enrage 讓到達狂暴時限的怪物狂暴，只觸發一次。
func (b *Battle) enrage() []Event {
	var events []Event
	for _, f := range b.order {
		if e := f.Enrage; e != nil && !f.enraged && f.Phase != PhaseDefeated && b.tick >= e.After {
			f.enraged = true
			events = append(events, Event{Tick: b.tick, Kind: EventEnraged, ActorID: f.ID, Line: e.Line})
		}
	}
	return events
}

// advancePhases 讓 HP 降到門檻的怪物換招式組。一次跨過多個門檻時直接進入最深的階段，只送一個事件。
// 進行中的動作照常完成，新招式組從下一次選招開始。
func (b *Battle) advancePhases() []Event {
	var events []Event
	for _, f := range b.order {
		if f.Phase == PhaseDefeated {
			continue
		}
		next := f.phase
		for next < len(f.Phases) && float64(f.HP) <= f.Phases[next].HPBelow*float64(f.MaxHP) {
			next++
		}
		if next == f.phase {
			continue
		}
		f.phase = next
		p := f.Phases[next-1]
		f.Moves = p.Moves
		events = append(events, Event{Tick: b.tick, Kind: EventPhaseChanged, ActorID: f.ID, Phase: next + 1, Line: p.Line})
	}
	return events
}

// bossFromContent 把怪物資料檔的階段與狂暴設定填入 f。
func bossFromContent(f *Fighter, m content.Monster) {
	for _, p := range m.Phases {
		phase := BossPhase{HPBelow: p.HPBelow, Line: p.Line}
		for _, move := range p.Moves {
			phase.Moves = append(phase.Moves, Move{SkillID: move.SkillID, Weight: move.Weight})
		}
		f.Phases = append(f.Phases, phase)
	}
	if m.Enrage != nil {
		f.Enrage = &Enrage{After: Tick(m.Enrage.After), Multiplier: m.Enrage.AttackMultiplier, Line: m.Enrage.Line}
	}
}
